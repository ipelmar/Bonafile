package chain

import (
	"context"
	"errors"
	"math/big"
	"net/http"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

type ReviewStatus struct {
	Source    string
	Proposer  common.Address
	Approvals *big.Int
	Required  *big.Int
	Voted     bool
	Stale     bool
	Merged    bool
	Rebase    bool
}

func ReadReview(ctx context.Context, manifest, endpoint, name, cid, account string, client *http.Client) (ReviewStatus, error) {
	if account != "" && !validAddress(account) {
		return ReviewStatus{}, errors.New("invalid reviewer address")
	}
	addr := common.HexToAddress(account)
	args := encodeStringArgumentsFixed([]string{name, cid}, [][]byte{common.LeftPadBytes(addr.Bytes(), 32)})
	raw, err := callView(ctx, manifest, endpoint, "getReview(string,string,address)", args, client)
	if err != nil {
		return ReviewStatus{}, err
	}
	fields := []abi.ArgumentMarshaling{{Name: "source", Type: "string"}, {Name: "proposer", Type: "address"}, {Name: "approvals", Type: "uint256"}, {Name: "required", Type: "uint256"}, {Name: "voted", Type: "bool"}, {Name: "stale", Type: "bool"}, {Name: "merged", Type: "bool"}, {Name: "rebase", Type: "bool"}}
	tuple, err := abi.NewType("tuple", "", fields)
	if err != nil {
		return ReviewStatus{}, err
	}
	result, err := (abi.Arguments{{Type: tuple}}).Unpack(raw)
	if err != nil {
		return ReviewStatus{}, err
	}
	return *abi.ConvertType(result[0], new(ReviewStatus)).(*ReviewStatus), nil
}
