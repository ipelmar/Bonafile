package ipfs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
)

const (
	maxPinLookupBytes  = 1 << 20
	maxPinnedListBytes = 16 << 20
)

// Pin keeps a CID protected from local garbage collection while Kubo is online.
func (k *Kubo) Pin(ctx context.Context, cid string) error {
	return k.pin(ctx, "pin/add", cid)
}

// Unpin removes the local pin. Kubo may keep cached blocks until garbage
// collection, and other nodes may continue serving their copies.
func (k *Kubo) Unpin(ctx context.Context, cid string) error {
	return k.pin(ctx, "pin/rm", cid)
}

func (k *Kubo) pin(ctx context.Context, method, cid string) error {
	if !validCIDToken(cid) {
		return errors.New("expected a bare IPFS content identifier")
	}
	args := url.Values{"arg": {"/ipfs/" + cid}, "recursive": {"true"}}
	if method == "pin/add" {
		args.Set("progress", "false")
	}
	resp, err := k.request(ctx, method, args, nil, "")
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(io.Discard, resp.Body)
	closeErr := resp.Body.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return err
	}
	return nil
}

// IsPinned reports whether the CID is recursively pinned on this node.
func (k *Kubo) IsPinned(ctx context.Context, cid string) (bool, error) {
	if !validCIDToken(cid) {
		return false, errors.New("expected a bare IPFS content identifier")
	}
	resp, err := k.request(ctx, "pin/ls", url.Values{
		"arg":     {"/ipfs/" + cid},
		"type":    {"recursive"},
		"offline": {"true"},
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
			Keys map[string]json.RawMessage `json:"Keys"`
		} `json:"PinLsList"`
		// Kubo 0.43 returns Keys at the top level for a query with arg.
		Keys map[string]json.RawMessage `json:"Keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxPinLookupBytes)).Decode(&result); err != nil {
		return false, err
	}
	if result.PinLsObject.CID != "" {
		return sameCID(result.PinLsObject.CID, cid), nil
	}
	keys := result.PinLsList.Keys
	if keys == nil {
		keys = result.Keys
	}
	for pinnedCID := range keys {
		if sameCID(pinnedCID, cid) {
			return true, nil
		}
	}
	return false, nil
}

func sameCID(a, b string) bool {
	clean := func(value string) string {
		value = strings.TrimSpace(value)
		value = strings.TrimPrefix(value, "/ipfs/")
		return strings.TrimSuffix(value, "/")
	}
	return clean(a) == clean(b)
}

// PinnedCIDs returns the roots recursively pinned by this Kubo node.
func (k *Kubo) PinnedCIDs(ctx context.Context) (map[string]struct{}, error) {
	resp, err := k.request(ctx, "pin/ls", url.Values{"type": {"recursive"}}, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var result struct {
		PinLsList struct {
			Keys map[string]json.RawMessage `json:"Keys"`
		} `json:"PinLsList"`
		// Older Kubo builds have returned the list fields at the root.
		Keys map[string]json.RawMessage `json:"Keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxPinnedListBytes)).Decode(&result); err != nil {
		return nil, err
	}
	keys := result.PinLsList.Keys
	if keys == nil {
		keys = result.Keys
	}
	pinned := make(map[string]struct{}, len(keys))
	for cid := range keys {
		pinned[cid] = struct{}{}
	}
	return pinned, nil
}
