package ipfs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
)

const (
	queryErrorEvent    = 3 // libp2p routing.QueryError
	providerEvent      = 4 // libp2p routing.Provider
	maxRoutingResponse = 8 << 20
)

// HasLocalRoot queries the local blockstore without fetching blocks from peers.
func (k *Kubo) HasLocalRoot(ctx context.Context, cid string) (bool, error) {
	if !validCIDToken(cid) {
		return false, errors.New("expected a bare IPFS content identifier")
	}
	resp, err := k.request(ctx, "block/stat", url.Values{"arg": {cid}, "offline": {"true"}}, nil, "")
	if err != nil {
		message := strings.ToLower(err.Error())
		if strings.Contains(message, "block was not found locally") || strings.Contains(message, "ipld: could not find") {
			return false, nil
		}
		return false, err
	}
	defer resp.Body.Close()
	var stat struct{ Key string }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&stat); err != nil {
		return false, err
	}
	if stat.Key == "" {
		return false, errors.New("Kubo returned an empty block key")
	}
	return true, nil
}

// FindProviders returns distinct peer IDs reported by routing. It keeps any
// observations received before an error or timeout.
func (k *Kubo) FindProviders(ctx context.Context, cid string, limit int) (map[string]struct{}, error) {
	if !validCIDToken(cid) || limit < 1 {
		return nil, errors.New("invalid provider lookup")
	}
	args := url.Values{"arg": {cid}, "num-providers": {strconv.Itoa(limit)}}
	resp, err := k.request(ctx, "routing/findprovs", args, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	peers := make(map[string]struct{})
	body := &io.LimitedReader{R: resp.Body, N: maxRoutingResponse}
	decoder := json.NewDecoder(body)
	routingError := false
	for {
		var event struct {
			Type      int
			Message   string
			Responses []struct{ ID string }
		}
		switch err := decoder.Decode(&event); {
		case errors.Is(err, io.EOF):
			if routingError || body.N == 0 || resp.Trailer.Get("X-Stream-Error") != "" {
				return peers, errors.New("incomplete IPFS routing response")
			}
			return peers, ctx.Err()
		case err != nil:
			return peers, fmt.Errorf("read IPFS routing events: %w", err)
		case event.Type == queryErrorEvent || event.Message != "":
			routingError = true
		case event.Type == providerEvent:
			for _, peer := range event.Responses {
				if peer.ID != "" {
					peers[peer.ID] = struct{}{}
				}
			}
			if len(peers) >= limit {
				return peers, nil
			}
		}
	}
}
