package chain

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"strings"
)

// Projects returns contract projects in creation order.
func Projects(ctx context.Context, manifest, endpoint string, client *http.Client) ([]string, error) {
	data, err := callView(ctx, manifest, endpoint, "getLastProjects()", nil, client)
	if err != nil {
		return nil, err
	}
	return decodeStringArray(data)
}

// Participants returns the addresses registered as project contributors.
func Participants(ctx context.Context, manifest, endpoint, project string, client *http.Client) ([]string, error) {
	args, err := encodeStringArguments(project)
	if err != nil {
		return nil, err
	}
	data, err := callView(ctx, manifest, endpoint, "getParticipants(string)", args, client)
	if err != nil {
		return nil, err
	}
	start, err := readWord(data, 0)
	if err != nil {
		return nil, err
	}
	count, err := readWord(data, int(start))
	if err != nil {
		return nil, err
	}
	if count > maxChanges || count > uint64((len(data)-int(start)-32)/32) {
		return nil, errors.New("contract returned an invalid contributor list")
	}
	result := make([]string, 0, int(count))
	for index := uint64(0); index < count; index++ {
		offset := int(start) + 32 + int(index)*32
		if offset > len(data)-32 {
			return nil, errors.New("contract returned a truncated contributor list")
		}
		result = append(result, "0x"+hex.EncodeToString(data[offset+12:offset+32]))
	}
	return result, nil
}

// TokenValue reads a token-related uint256 view from the project contract.
func TokenValue(ctx context.Context, manifest, endpoint, signature, account, project string, client *http.Client) (*big.Int, error) {
	var args []byte
	switch signature {
	case "getTotalTokens(string)", "getLastDistriubtionTime(string)":
		var err error
		args, err = encodeStringArguments(project)
		if err != nil {
			return nil, err
		}
	case "getBalance(address,string)", "getPendingTokens(address,string)", "getDistributionBalanceOf(address,string)":
		if !validAddress(account) {
			return nil, errors.New("account must be a 20-byte EVM address")
		}
		address, _ := hex.DecodeString(account[2:])
		args = make([]byte, 96+((len(project)+31)/32)*32)
		copy(args[12:32], address)
		putWord(args[32:64], 64)
		putWord(args[64:96], uint64(len(project)))
		copy(args[96:], project)
	default:
		return nil, fmt.Errorf("unsupported token view %q", signature)
	}
	data, err := callView(ctx, manifest, endpoint, signature, args, client)
	if err != nil {
		return nil, err
	}
	if len(data) < 32 {
		return nil, errors.New("contract returned a truncated token value")
	}
	return new(big.Int).SetBytes(data[:32]), nil
}

// DefaultAccount selects an explicitly configured account, or the first
// account exposed by the RPC node for read-only account-specific views.
func DefaultAccount(ctx context.Context, endpoint, configured string, client *http.Client) (string, error) {
	if configured != "" {
		if !validAddress(configured) {
			return "", errors.New("account must be a 20-byte EVM address")
		}
		return configured, nil
	}
	if endpoint == "" {
		return "", errors.New("account is required; pass --from or set BONAFILE_FROM")
	}
	raw, err := rpcRaw(ctx, client, endpoint, "eth_accounts", []any{})
	if err != nil {
		return "", err
	}
	var accounts []string
	if err := json.Unmarshal(raw, &accounts); err != nil {
		return "", err
	}
	if len(accounts) == 0 {
		return "", errors.New("RPC exposes no accounts; pass --from or set BONAFILE_FROM")
	}
	if !validAddress(accounts[0]) {
		return "", errors.New("RPC returned an invalid account address")
	}
	return accounts[0], nil
}

// AccountForDeployment resolves the configured account or the first account
// unlocked by the deployment's default RPC endpoint.
func AccountForDeployment(ctx context.Context, manifest, endpoint, configured string, client *http.Client) (string, error) {
	if configured != "" {
		return DefaultAccount(ctx, endpoint, configured, client)
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		return "", err
	}
	var deployment transactionDeployment
	if err := json.Unmarshal(data, &deployment); err != nil {
		return "", err
	}
	if endpoint == "" {
		endpoint, err = defaultRPC(deployment.ChainID)
		if err != nil {
			return "", err
		}
	}
	return DefaultAccount(ctx, endpoint, "", client)
}

// StartDistribution starts the next project token distribution round.
func StartDistribution(ctx context.Context, manifest, endpoint, from, project string, signer *TransactionSigner, client *http.Client) (string, error) {
	args, err := encodeStringArguments(project)
	if err != nil {
		return "", err
	}
	return SendTransaction(ctx, manifest, endpoint, from, signer, "startDistribution(string)", args, client)
}

// ClaimTokens claims the caller's pending project voting tokens.
func ClaimTokens(ctx context.Context, manifest, endpoint, from, project string, signer *TransactionSigner, client *http.Client) (string, error) {
	args, err := encodeStringArguments(project)
	if err != nil {
		return "", err
	}
	return SendTransaction(ctx, manifest, endpoint, from, signer, "claimPendingTokens(string)", args, client)
}

// DistributeTokens assigns voting tokens to existing project participants.
func DistributeTokens(ctx context.Context, manifest, endpoint, from, project string, recipients []string, amounts []*big.Int, signer *TransactionSigner, client *http.Client) (string, error) {
	if len(recipients) == 0 || len(recipients) != len(amounts) {
		return "", errors.New("provide the same nonzero number of recipients and amounts")
	}
	for _, recipient := range recipients {
		if !validAddress(recipient) {
			return "", fmt.Errorf("invalid recipient address %q", recipient)
		}
	}
	recipientsData := make([]byte, 32+len(recipients)*32)
	putWord(recipientsData[:32], uint64(len(recipients)))
	for index, recipient := range recipients {
		address, _ := hex.DecodeString(strings.TrimPrefix(recipient, "0x"))
		copy(recipientsData[32+index*32+12:32+(index+1)*32], address)
	}
	amountsData := make([]byte, 32+len(amounts)*32)
	putWord(amountsData[:32], uint64(len(amounts)))
	for index, amount := range amounts {
		if amount == nil || amount.Sign() < 0 || amount.BitLen() > 256 {
			return "", fmt.Errorf("invalid token amount at position %d", index+1)
		}
		amount.FillBytes(amountsData[32+index*32 : 32+(index+1)*32])
	}
	headLength := 96
	args := make([]byte, headLength)
	putWord(args[:32], uint64(headLength))
	putWord(args[32:64], uint64(headLength+len(recipientsData)))
	putWord(args[64:96], uint64(headLength+len(recipientsData)+len(amountsData)))
	args = append(args, recipientsData...)
	args = append(args, amountsData...)
	args = append(args, encodeDynamicBytes([]byte(project))...)
	return SendTransaction(ctx, manifest, endpoint, from, signer, "distribute(address[],uint256[],string)", args, client)
}
