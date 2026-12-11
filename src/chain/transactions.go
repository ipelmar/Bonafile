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
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts/keystore"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"golang.org/x/crypto/sha3"
)

// TransactionSigner selects an encrypted local keystore account.
type TransactionSigner struct {
	KeystoreDir string
	From        string
	Password    string
}

func WalletAccounts(directory string) []string {
	store := keystore.NewKeyStore(directory, keystore.StandardScryptN, keystore.StandardScryptP)
	accounts := store.Accounts()
	result := make([]string, 0, len(accounts))
	for _, account := range accounts {
		result = append(result, account.Address.Hex())
	}
	return result
}

func WalletCreate(directory, password string) (string, error) {
	store := keystore.NewKeyStore(directory, keystore.StandardScryptN, keystore.StandardScryptP)
	account, err := store.NewAccount(password)
	if err != nil {
		return "", err
	}
	return account.Address.Hex(), nil
}

func WalletImport(directory, privateKey, password string) (string, error) {
	key, err := crypto.HexToECDSA(strings.TrimPrefix(strings.TrimSpace(privateKey), "0x"))
	if err != nil {
		return "", fmt.Errorf("invalid private key: %w", err)
	}
	defer key.D.SetInt64(0)
	store := keystore.NewKeyStore(directory, keystore.StandardScryptN, keystore.StandardScryptP)
	account, err := store.ImportECDSA(key, password)
	if err != nil {
		return "", err
	}
	return account.Address.Hex(), nil
}

type transactionDeployment struct {
	Address string `json:"address"`
	ChainID uint64 `json:"chainId"`
}

type transactionResult struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// HistoryHash computes keccak256(abi.encode(history)), the optimistic-lock
// value expected by the branch and merge contract methods.
func HistoryHash(history []string) [32]byte {
	array := make([]byte, 32+len(history)*32)
	putWord(array[:32], uint64(len(history)))
	tail := make([]byte, 0)
	for i, entry := range history {
		putWord(array[32+i*32:32+(i+1)*32], uint64(len(history)*32+len(tail)))
		encoded := encodeDynamicBytes([]byte(entry))
		tail = append(tail, encoded...)
	}
	encoded := make([]byte, 32)
	putWord(encoded, 32)
	encoded = append(encoded, array...)
	encoded = append(encoded, tail...)
	hash := sha3.NewLegacyKeccak256()
	_, _ = hash.Write(encoded)
	var result [32]byte
	copy(result[:], hash.Sum(nil))
	return result
}

// CreateBranch submits createBranch(source, branch) using an account unlocked
// by the configured JSON-RPC node.
func CreateBranch(ctx context.Context, manifest, endpoint, from, source, branch string, signer *TransactionSigner, client *http.Client) (string, error) {
	args := encodeStringArgumentsMany(source, branch)
	return SendTransaction(ctx, manifest, endpoint, from, signer, "createBranch(string,string)", args, client)
}

// ForkProject submits forkProject(source, name) using an RPC-unlocked account.
func ForkProject(ctx context.Context, manifest, endpoint, from, source, name string, signer *TransactionSigner, client *http.Client) (string, error) {
	return SendTransaction(ctx, manifest, endpoint, from, signer, "forkProject(string,string)", encodeStringArgumentsMany(source, name), client)
}

// CreateProject publishes an IPFS base snapshot as a new contract project.
func CreateProject(ctx context.Context, manifest, endpoint, from, cid, name string, signer *TransactionSigner, client *http.Client) (string, error) {
	return SendTransaction(ctx, manifest, endpoint, from, signer, "createProject(string,string)", encodeStringArgumentsMany(cid, name), client)
}

// ProposeBranchCommit publishes a previously uploaded IPFS patch for review.
func ProposeBranchCommit(ctx context.Context, manifest, endpoint, from, branch, cid string, history []string, signer *TransactionSigner, client *http.Client) (string, error) {
	hash := HistoryHash(history)
	args := encodeStringArgumentsFixed([]string{branch, cid}, [][]byte{hash[:]})
	return SendTransaction(ctx, manifest, endpoint, from, signer, "proposeBranchCommit(string,string,bytes32)", args, client)
}

// ProposeMerge submits a merge patch pinned to both current branch histories.
func ProposeMerge(ctx context.Context, manifest, endpoint, from, source, target, cid string, sourceHistory, targetHistory []string, signer *TransactionSigner, client *http.Client) (string, error) {
	args := encodeMergeProposal(source, target, cid, HistoryHash(sourceHistory), HistoryHash(targetHistory))
	return SendTransaction(ctx, manifest, endpoint, from, signer, "proposeMerge((string,string,string,bytes32,bytes32))", args, client)
}

// Vote submits or withdraws the caller's vote on a pending patch review.
func Vote(ctx context.Context, manifest, endpoint, from, target, cid string, approve bool, signer *TransactionSigner, client *http.Client) (string, error) {
	return SendTransaction(ctx, manifest, endpoint, from, signer, "voteForReview(string,string,bool)", encodeTwoStringsBool(target, cid, approve), client)
}

// SendTransaction signs locally when a keystore signer is configured. Without
// one, it falls back to eth_sendTransaction for local development nodes.
func SendTransaction(ctx context.Context, manifest, endpoint, from string, signer *TransactionSigner, signature string, arguments []byte, client *http.Client) (string, error) {
	data, err := os.ReadFile(manifest)
	if err != nil {
		return "", fmt.Errorf("read contract deployment %q: %w", manifest, err)
	}
	var deployed transactionDeployment
	if err := json.Unmarshal(data, &deployed); err != nil {
		return "", fmt.Errorf("decode contract deployment: %w", err)
	}
	if deployed.ChainID == 0 || !validAddress(deployed.Address) {
		return "", errors.New("contract deployment has an invalid address or chain ID")
	}
	if endpoint == "" {
		endpoint, err = defaultRPC(deployed.ChainID)
		if err != nil {
			return "", err
		}
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", errors.New("chain RPC must be an HTTP(S) URL")
	}
	if client == nil {
		client = http.DefaultClient
	}
	chainHex, err := rpc(ctx, client, endpoint, "eth_chainId", []any{})
	if err != nil {
		return "", err
	}
	chainID, ok := new(big.Int).SetString(strings.TrimPrefix(chainHex, "0x"), 16)
	if !ok || !chainID.IsUint64() || chainID.Uint64() != deployed.ChainID {
		return "", fmt.Errorf("RPC chain does not match deployment: manifest expects %d, RPC reports %s", deployed.ChainID, chainHex)
	}
	if signer != nil && signer.KeystoreDir != "" {
		if signer.From == "" {
			signer.From = from
		}
		calldata := append(functionSelector(signature), arguments...)
		return sendSignedTransaction(ctx, endpoint, deployed, signer, calldata)
	}
	if from == "" {
		accountsRaw, err := rpcRaw(ctx, client, endpoint, "eth_accounts", []any{})
		if err != nil {
			return "", fmt.Errorf("get RPC accounts (pass --from if needed): %w", err)
		}
		var accounts []string
		if err := json.Unmarshal(accountsRaw, &accounts); err != nil {
			return "", fmt.Errorf("decode RPC accounts: %w", err)
		}
		if len(accounts) == 0 {
			return "", errors.New("no RPC-unlocked account found; configure an unlocked account or pass --from")
		}
		from = accounts[0]
	}
	if !validAddress(from) {
		return "", errors.New("--from must be a 20-byte EVM address")
	}
	calldata := append(functionSelector(signature), arguments...)
	transaction := map[string]string{"from": from, "to": deployed.Address, "data": "0x" + hex.EncodeToString(calldata)}
	hash, err := rpc(ctx, client, endpoint, "eth_sendTransaction", []any{transaction})
	if err != nil {
		return "", fmt.Errorf("submit transaction (the RPC must control --from): %w", err)
	}
	if len(hash) != 66 || !strings.HasPrefix(hash, "0x") {
		return "", fmt.Errorf("RPC returned an invalid transaction hash %q", hash)
	}
	return hash, nil
}

func sendSignedTransaction(ctx context.Context, endpoint string, deployed transactionDeployment, signer *TransactionSigner, data []byte) (string, error) {
	if signer.Password == "" {
		return "", errors.New("keystore password is empty")
	}
	store := keystore.NewKeyStore(signer.KeystoreDir, keystore.StandardScryptN, keystore.StandardScryptP)
	available := store.Accounts()
	if len(available) == 0 {
		return "", fmt.Errorf("no accounts in keystore %s; run `bonafile wallet import`", signer.KeystoreDir)
	}
	account := available[0]
	if signer.From != "" {
		found := false
		for _, candidate := range available {
			if strings.EqualFold(candidate.Address.Hex(), signer.From) {
				account, found = candidate, true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("account %s is not in keystore %s", signer.From, signer.KeystoreDir)
		}
	}
	keyData, err := os.ReadFile(account.URL.Path)
	if err != nil {
		return "", fmt.Errorf("read encrypted wallet %s: %w", account.Address.Hex(), err)
	}
	key, err := keystore.DecryptKey(keyData, signer.Password)
	if err != nil {
		return "", errors.New("could not decrypt wallet; check the keystore password")
	}
	defer key.PrivateKey.D.SetInt64(0)
	if key.Address != account.Address {
		return "", errors.New("keystore account address does not match its key")
	}
	client, err := ethclient.DialContext(ctx, endpoint)
	if err != nil {
		return "", fmt.Errorf("connect to Ethereum RPC: %w", err)
	}
	defer client.Close()
	chainID, err := client.ChainID(ctx)
	if err != nil {
		return "", fmt.Errorf("read RPC chain ID: %w", err)
	}
	if !chainID.IsUint64() || chainID.Uint64() != deployed.ChainID {
		return "", fmt.Errorf("RPC chain does not match deployment: manifest expects %d, RPC reports %s", deployed.ChainID, chainID)
	}
	nonce, err := client.PendingNonceAt(ctx, account.Address)
	if err != nil {
		return "", fmt.Errorf("read wallet nonce: %w", err)
	}
	to := common.HexToAddress(deployed.Address)
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		return "", fmt.Errorf("read suggested gas price: %w", err)
	}
	// Use JSON-RPC directly here instead of ethclient.EstimateGas. Some
	// compatible nodes (including Hardhat) interpret the newer `input` field
	// emitted by recent go-ethereum versions differently from `data`.
	gasResult, err := rpcRaw(ctx, http.DefaultClient, endpoint, "eth_estimateGas", []any{map[string]string{
		"from": account.Address.Hex(),
		"to":   to.Hex(),
		"data": "0x" + hex.EncodeToString(data),
	}})
	if err != nil {
		return "", fmt.Errorf("estimate contract transaction: %w", err)
	}
	var gasHex string
	if err := json.Unmarshal(gasResult, &gasHex); err != nil {
		return "", fmt.Errorf("decode estimated gas: %w", err)
	}
	gasLimit, err := strconv.ParseUint(gasHex, 0, 64)
	if err != nil {
		return "", fmt.Errorf("parse estimated gas %q: %w", gasHex, err)
	}
	gasLimit += gasLimit/5 + 10_000
	tx := types.NewTransaction(nonce, to, new(big.Int), gasLimit, gasPrice, data)
	signed, err := types.SignTx(tx, types.LatestSignerForChainID(chainID), key.PrivateKey)
	if err != nil {
		return "", fmt.Errorf("sign transaction: %w", err)
	}
	if err := client.SendTransaction(ctx, signed); err != nil {
		return "", fmt.Errorf("broadcast signed transaction: %w", err)
	}
	return signed.Hash().Hex(), nil
}

func rpcRaw(ctx context.Context, client *http.Client, endpoint, method string, params []any) (json.RawMessage, error) {
	body, err := json.Marshal(rpcRequest{JSONRPC: "2.0", ID: 1, Method: method, Params: params})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("chain RPC %s: %w", method, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("chain RPC %s returned %s", method, response.Status)
	}
	var result transactionResult
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResultBytes)).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode chain RPC %s: %w", method, err)
	}
	if result.Error != nil {
		return nil, fmt.Errorf("chain RPC %s failed (%d): %s", method, result.Error.Code, result.Error.Message)
	}
	if len(result.Result) == 0 || string(result.Result) == "null" {
		return nil, fmt.Errorf("chain RPC %s returned no result", method)
	}
	return result.Result, nil
}

func validAddress(address string) bool {
	if len(address) != 42 || !strings.HasPrefix(address, "0x") {
		return false
	}
	decoded, err := hex.DecodeString(address[2:])
	return err == nil && len(decoded) == 20
}

func encodeStringArgumentsMany(values ...string) []byte {
	head := make([]byte, len(values)*32)
	tail := make([]byte, 0)
	for index, value := range values {
		putWord(head[index*32:(index+1)*32], uint64(len(head)+len(tail)))
		tail = append(tail, encodeDynamicBytes([]byte(value))...)
	}
	return append(head, tail...)
}

func encodeStringArgumentsFixed(values []string, fixed [][]byte) []byte {
	headLen := (len(values) + len(fixed)) * 32
	head := make([]byte, headLen)
	tail := make([]byte, 0)
	for index, value := range values {
		putWord(head[index*32:(index+1)*32], uint64(headLen+len(tail)))
		tail = append(tail, encodeDynamicBytes([]byte(value))...)
	}
	for index, word := range fixed {
		copy(head[(len(values)+index)*32:(len(values)+index+1)*32], word)
	}
	return append(head, tail...)
}

func encodeTwoStringsBool(first, second string, value bool) []byte {
	return encodeStringArgumentsFixed([]string{first, second}, [][]byte{boolWord(value)})
}

func encodeMergeProposal(source, target, cid string, sourceHash, targetHash [32]byte) []byte {
	tupleHeadLen := 5 * 32
	tuple := make([]byte, tupleHeadLen)
	tail := make([]byte, 0)
	for index, value := range []string{source, target, cid} {
		putWord(tuple[index*32:(index+1)*32], uint64(tupleHeadLen+len(tail)))
		tail = append(tail, encodeDynamicBytes([]byte(value))...)
	}
	copy(tuple[3*32:4*32], sourceHash[:])
	copy(tuple[4*32:5*32], targetHash[:])
	outer := make([]byte, 32)
	putWord(outer, 32)
	return append(append(outer, tuple...), tail...)
}

func encodeDynamicBytes(value []byte) []byte {
	padded := (len(value) + 31) / 32 * 32
	encoded := make([]byte, 32+padded)
	putWord(encoded[:32], uint64(len(value)))
	copy(encoded[32:], value)
	return encoded
}

func boolWord(value bool) []byte {
	word := make([]byte, 32)
	if value {
		binary.BigEndian.PutUint64(word[24:], 1)
	}
	return word
}

// WaitForTransaction waits for a mined receipt, returning a clear revert error.
func WaitForTransaction(ctx context.Context, manifest, endpoint, txHash string, client *http.Client) error {
	data, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}
	var deployed transactionDeployment
	if err := json.Unmarshal(data, &deployed); err != nil {
		return err
	}
	if endpoint == "" {
		endpoint, err = defaultRPC(deployed.ChainID)
		if err != nil {
			return err
		}
	}
	if client == nil {
		client = http.DefaultClient
	}
	ticker := time.NewTicker(700 * time.Millisecond)
	defer ticker.Stop()
	for {
		raw, err := rpcRaw(ctx, client, endpoint, "eth_getTransactionReceipt", []any{txHash})
		if err != nil && !strings.Contains(err.Error(), "returned no result") {
			return fmt.Errorf("read transaction receipt: %w", err)
		}
		if err == nil {
			var receipt struct {
				Status string `json:"status"`
			}
			if err := json.Unmarshal(raw, &receipt); err != nil {
				return err
			}
			switch receipt.Status {
			case "0x0":
				return errors.New("transaction was mined but reverted")
			case "0x1":
				return nil
			default:
				return errors.New("transaction receipt has no status")
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for transaction %s: %w", txHash, ctx.Err())
		case <-ticker.C:
		}
	}
}
