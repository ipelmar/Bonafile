package ipfs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
)

// Pin keeps a CID available on this Kubo node while its repository is online.
func (k *Kubo) Pin(ctx context.Context, cid string) error {
	return k.pin(ctx, "pin/add", cid)
}

// Unpin removes the local pin. Other nodes may still retain the CID.
func (k *Kubo) Unpin(ctx context.Context, cid string) error {
	return k.pin(ctx, "pin/rm", cid)
}

func (k *Kubo) pin(ctx context.Context, method, cid string) error {
	if !validCIDToken(cid) {
		return errors.New("expected a bare IPFS content identifier")
	}
	resp, err := k.request(ctx, method, url.Values{"arg": {"/ipfs/" + cid}}, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}

// IsPinned reports whether the CID is recursively pinned on this node.
func (k *Kubo) IsPinned(ctx context.Context, cid string) (bool, error) {
	if !validCIDToken(cid) {
		return false, errors.New("expected a bare IPFS content identifier")
	}
	resp, err := k.request(ctx, "pin/ls", url.Values{
		"arg":  {"/ipfs/" + cid},
		"type": {"recursive"},
	}, nil, "")
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not pinned") {
			return false, nil
		}
		return false, err
	}
	defer resp.Body.Close()
	var result struct {
		PinLsObject struct {
			CID string `json:"Cid"`
		} `json:"PinLsObject"`
		PinLsList struct {
			Keys map[string]json.RawMessage
		} `json:"PinLsList"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return false, err
	}
	if result.PinLsObject.CID != "" {
		return result.PinLsObject.CID == cid, nil
	}
	_, found := result.PinLsList.Keys[cid]
	return found, nil
}
