// Package chain reads Bonafile's public project history from an EVM contract.
package chain

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/ipelmar/bonafile/src/config"
	"golang.org/x/crypto/sha3"
)

const (
	functionSignature = "getChangesOrProposals(string,bool)"
	branchesSignature = "getBranches(string)"
	maxResultBytes    = 16 << 20
	maxChanges        = 100_000
)

type deployment struct {
	Address string `json:"address"`
	ChainID uint64 `json:"chainId"`
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

type rpcResponse struct {
	Result string `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// AcceptedChanges returns the current accepted patch CIDs for a contract project.
func AcceptedChanges(ctx context.Context, manifestPath, endpoint, projectName string, client *http.Client) ([]string, error) {
	return ProjectChanges(ctx, manifestPath, endpoint, projectName, true, client)
}

// ProjectChanges returns either accepted history or outstanding proposal CIDs.
func ProjectChanges(ctx context.Context, manifestPath, endpoint, projectName string, accepted bool, client *http.Client) ([]string, error) {
	arguments, err := encodeStringBoolArguments(projectName, accepted)
	if err != nil {
		return nil, err
	}
	encoded, err := callView(ctx, manifestPath, endpoint, functionSignature, arguments, client)
	if err != nil {
		kind := "pending proposals"
		if accepted {
			kind = "accepted history"
		}
		return nil, fmt.Errorf("read %s for %q: %w", kind, projectName, err)
	}
	changes, err := decodeStringArray(encoded)
	if err != nil {
		kind := "pending proposals"
		if accepted {
			kind = "accepted project history"
		}
		return nil, fmt.Errorf("decode %s: %w", kind, err)
	}
	return changes, nil
}

// RepositoryBranches returns all feature branch contract names for a repository.
func RepositoryBranches(ctx context.Context, manifestPath, endpoint, projectName string, client *http.Client) ([]string, error) {
	arguments, err := encodeStringArguments(projectName)
	if err != nil {
		return nil, err
	}
	encoded, err := callView(ctx, manifestPath, endpoint, branchesSignature, arguments, client)
	if err != nil {
		return nil, fmt.Errorf("read branches for %q: %w", projectName, err)
	}
	branches, err := decodeStringArray(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode project branches: %w", err)
	}
	return branches, nil
}

// ChangeMaker returns the wallet address that authored an accepted patch.
func ChangeMaker(ctx context.Context, manifestPath, endpoint, projectName, cid string, client *http.Client) (string, error) {
	arguments := encodeStringArgumentsMany(projectName, cid)
	encoded, err := callView(ctx, manifestPath, endpoint, "getChangeMaker(string,string)", arguments, client)
	if err != nil {
		return "", fmt.Errorf("read author for %s: %w", cid, err)
	}
	if len(encoded) < 32 {
		return "", errors.New("contract returned an invalid author address")
	}
	address := hex.EncodeToString(encoded[len(encoded)-20:])
	if strings.Trim(address, "0") == "" {
		return "", errors.New("patch has no on-chain author")
	}
	return "0x" + address, nil
}

// MergeCheckpointLength returns the source history length included by the
// latest accepted merge from source into target, or zero when none exists.
func MergeCheckpointLength(ctx context.Context, manifestPath, endpoint, target, source string, client *http.Client) (uint64, error) {
	arguments := encodeStringArgumentsMany(target, source)
	encoded, err := callView(ctx, manifestPath, endpoint, "getMergeCheckpoint(string,string)", arguments, client)
	if err != nil {
		return 0, fmt.Errorf("read merge checkpoint: %w", err)
	}
	if len(encoded) < 64 {
		return 0, errors.New("contract returned a truncated merge checkpoint")
	}
	start, err := readWord(encoded, 0)
	if err != nil || start > uint64(len(encoded)-32) {
		return 0, errors.New("contract returned an invalid merge checkpoint")
	}
	return readWord(encoded, int(start)+32)
}

func callView(ctx context.Context, manifestPath, endpoint, signature string, arguments []byte, client *http.Client) ([]byte, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read contract deployment %q: %w", manifestPath, err)
	}
	var deployed deployment
	if err := json.Unmarshal(data, &deployed); err != nil {
		return nil, fmt.Errorf("decode contract deployment: %w", err)
	}
	address, err := hex.DecodeString(strings.TrimPrefix(deployed.Address, "0x"))
	if err != nil || len(address) != 20 {
		return nil, errors.New("contract deployment has an invalid address")
	}
	if deployed.ChainID == 0 {
		return nil, errors.New("contract deployment is missing its chain ID")
	}
	if endpoint == "" {
		endpoint, err = defaultRPC(deployed.ChainID)
		if err != nil {
			return nil, err
		}
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("chain RPC must be an HTTP(S) URL")
	}
	if client == nil {
		client = http.DefaultClient
	}

	chainHex, err := rpc(ctx, client, endpoint, "eth_chainId", []any{})
	if err != nil {
		return nil, err
	}
	chainID, ok := new(big.Int).SetString(strings.TrimPrefix(chainHex, "0x"), 16)
	if !ok || !chainID.IsUint64() || chainID.Uint64() != deployed.ChainID {
		return nil, fmt.Errorf("RPC chain does not match deployment: manifest expects %d, RPC reports %s", deployed.ChainID, chainHex)
	}

	callData := append(functionSelector(signature), arguments...)
	call := map[string]string{"to": deployed.Address, "data": "0x" + hex.EncodeToString(callData)}
	result, err := rpc(ctx, client, endpoint, "eth_call", []any{call, "latest"})
	if err != nil {
		return nil, err
	}
	encoded, err := hex.DecodeString(strings.TrimPrefix(result, "0x"))
	if err != nil {
		return nil, fmt.Errorf("decode contract response: %w", err)
	}
	return encoded, nil
}

func defaultRPC(chainID uint64) (string, error) {
	switch chainID {
	case config.LocalChainID:
		return config.DefaultLocalChainRPC, nil
	case 11155111:
		return "https://ethereum-sepolia-rpc.publicnode.com", nil
	default:
		return "", fmt.Errorf("no default RPC for chain %d; set BONAFILE_CHAIN_RPC", chainID)
	}
}

func rpc(ctx context.Context, client *http.Client, endpoint, method string, params []any) (string, error) {
	body, err := json.Marshal(rpcRequest{JSONRPC: "2.0", ID: 1, Method: method, Params: params})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("chain RPC %s: %w", method, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return "", fmt.Errorf("chain RPC %s returned %s: %s", method, response.Status, strings.TrimSpace(string(detail)))
	}
	var result rpcResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResultBytes)).Decode(&result); err != nil {
		return "", fmt.Errorf("decode chain RPC %s response: %w", method, err)
	}
	if result.Error != nil {
		return "", fmt.Errorf("chain RPC %s failed (%d): %s", method, result.Error.Code, result.Error.Message)
	}
	if result.Result == "" {
		return "", fmt.Errorf("chain RPC %s returned no result", method)
	}
	return result.Result, nil
}

func functionSelector(signature string) []byte {
	hash := sha3.NewLegacyKeccak256()
	_, _ = hash.Write([]byte(signature))
	return hash.Sum(nil)[:4]
}

func encodeStringArguments(value string) ([]byte, error) {
	if strings.TrimSpace(value) == "" {
		return nil, errors.New("project name cannot be empty")
	}
	if len(value) > 128 {
		return nil, errors.New("project name exceeds the contract's 128-byte limit")
	}
	stringWords := (len(value) + 31) / 32
	arguments := make([]byte, 64+stringWords*32)
	putWord(arguments[:32], 32)
	putWord(arguments[32:64], uint64(len(value)))
	copy(arguments[64:], value)
	return arguments, nil
}

func encodeStringBoolArguments(value string, accepted bool) ([]byte, error) {
	if strings.TrimSpace(value) == "" {
		return nil, errors.New("project name cannot be empty")
	}
	if len(value) > 128 {
		return nil, errors.New("project name exceeds the contract's 128-byte limit")
	}
	stringWords := (len(value) + 31) / 32
	arguments := make([]byte, 96+stringWords*32)
	putWord(arguments[:32], 64)
	if accepted {
		putWord(arguments[32:64], 1)
	}
	putWord(arguments[64:96], uint64(len(value)))
	copy(arguments[96:], value)
	return arguments, nil
}

func putWord(word []byte, value uint64) {
	binary.BigEndian.PutUint64(word[len(word)-8:], value)
}

func decodeStringArray(data []byte) ([]string, error) {
	arrayStartOffset, err := readWord(data, 0)
	if err != nil {
		return nil, err
	}
	if arrayStartOffset > uint64(len(data)-32) {
		return nil, errors.New("contract returned an invalid array offset")
	}
	arrayStart := int(arrayStartOffset)
	count, err := readWord(data, arrayStart)
	if err != nil {
		return nil, err
	}
	if count > maxChanges {
		return nil, fmt.Errorf("contract returned too many changes (%d)", count)
	}
	if count > uint64((len(data)-arrayStart-32)/32) {
		return nil, errors.New("contract response array is too large")
	}
	base := arrayStart + 32
	changes := make([]string, 0, int(count))
	for index := uint64(0); index < count; index++ {
		relative, err := readWord(data, base+int(index)*32)
		if err != nil {
			return nil, err
		}
		if relative > uint64(len(data)-base) {
			return nil, errors.New("contract returned an invalid string offset")
		}
		stringStart := base + int(relative)
		length, err := readWord(data, stringStart)
		if err != nil {
			return nil, err
		}
		start := stringStart + 32
		if start > len(data) || length > uint64(len(data)-start) {
			return nil, errors.New("contract returned a truncated string")
		}
		changes = append(changes, string(data[start:start+int(length)]))
	}
	return changes, nil
}

func readWord(data []byte, offset int) (uint64, error) {
	if offset < 0 || offset > len(data)-32 {
		return 0, errors.New("contract returned a truncated ABI word")
	}
	word := data[offset : offset+32]
	for _, value := range word[:24] {
		if value != 0 {
			return 0, errors.New("contract ABI word exceeds supported size")
		}
	}
	return binary.BigEndian.Uint64(word[24:]), nil
}
