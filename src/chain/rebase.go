package chain

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

// CheckRebaseDeployment catches older generated manifests before uploading
// patches. Custom manifests without an ABI still use the RPC as authority.
func CheckRebaseDeployment(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var manifest struct{ ABI []struct{ Type, Name string } }
	if err := json.Unmarshal(data, &manifest); err != nil {
		return err
	}
	if manifest.ABI == nil {
		return nil
	}
	for _, item := range manifest.ABI {
		if item.Type == "function" && item.Name == "proposeRebase" {
			return nil
		}
	}
	return errors.New("this deployment does not support rebase reviews; use a deployment with proposeRebase")
}

func ProposeRebase(ctx context.Context, manifest, endpoint, from string, signer *TransactionSigner, client *http.Client, branch, onto, cid string, rewritten, original, base []string) (string, error) {
	data, err := rebaseArguments(branch, onto, cid, rewritten, original, base)
	if err != nil {
		return "", err
	}
	return SendTransaction(ctx, manifest, endpoint, from, signer, rebaseSignature, data, client)
}

const rebaseSignature = "proposeRebase(string,string,string,string[],bytes32,bytes32)"

func rebaseArguments(branch, onto, cid string, rewritten, original, base []string) ([]byte, error) {
	var inputs abi.Arguments
	for _, kind := range []string{"string", "string", "string", "string[]", "bytes32", "bytes32"} {
		typ, err := abi.NewType(kind, "", nil)
		if err != nil {
			return nil, err
		}
		inputs = append(inputs, abi.Argument{Type: typ})
	}
	return inputs.Pack(branch, onto, cid, rewritten, HistoryHash(original), HistoryHash(base))
}

// ReviewHistory returns the frozen replacement for a rebase review. Other
// pending reviews represent one patch on top of the accepted target.
func ReviewHistory(ctx context.Context, manifest, endpoint, name, cid string, accepted []string, client *http.Client) ([]string, error) {
	pending, err := ProjectChanges(ctx, manifest, endpoint, name, false, client)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(pending, cid) {
		return nil, errors.New("proposal is no longer pending")
	}
	raw, err := callView(ctx, manifest, endpoint, "getRebase(string,string)", encodeStringArgumentsMany(name, cid), client)
	if err != nil {
		return nil, err
	}
	array, err := abi.NewType("string[]", "", nil)
	if err != nil {
		return nil, err
	}
	values, err := (abi.Arguments{{Type: array}, {Type: array}}).Unpack(raw)
	if err != nil {
		return nil, err
	}
	replacement := values[1].([]string)
	if len(replacement) > 0 {
		return replacement, nil
	}
	return append(slices.Clone(accepted), cid), nil
}
