package project

import (
	"context"
	"errors"
	"fmt"

	"github.com/ipfs/go-cid"
)

const HistoryRepairBatchSize = 8

type historyCache interface {
	HasCompleteLocal(context.Context, string) (bool, error)
	FetchDAG(context.Context, string) error
}

type HistoryRepairResult struct {
	CID   string `json:"cid"`
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

// FetchMissingHistory fills the block cache without applying patches or changing pins.
func (s *Service) FetchMissingHistory(ctx context.Context, history []string) ([]HistoryRepairResult, error) {
	if len(history) == 0 || len(history) > HistoryRepairBatchSize {
		return nil, fmt.Errorf("supply between 1 and %d history CIDs", HistoryRepairBatchSize)
	}
	cache, ok := s.store.Storage.(historyCache)
	if !ok {
		return nil, errors.New("this storage service does not support history repair")
	}
	identifiers := make([]string, 0, len(history))
	seen := make(map[string]bool)
	for _, identifier := range history {
		decoded, err := cid.Decode(identifier)
		if err != nil {
			return nil, fmt.Errorf("invalid history CID %q: %w", identifier, err)
		}
		canonical := decoded.String()
		if !seen[canonical] {
			seen[canonical] = true
			identifiers = append(identifiers, canonical)
		}
	}
	results := make([]HistoryRepairResult, 0, len(identifiers))
	for _, identifier := range identifiers {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		results = append(results, repairObject(ctx, cache, identifier))
	}
	return results, nil
}

func repairObject(ctx context.Context, cache historyCache, identifier string) HistoryRepairResult {
	result := HistoryRepairResult{CID: identifier, State: "failed"}
	complete, err := cache.HasCompleteLocal(ctx, identifier)
	if err == nil && complete {
		result.State = "cached"
		return result
	}
	if err == nil {
		err = cache.FetchDAG(ctx, identifier)
	}
	if err == nil {
		complete, err = cache.HasCompleteLocal(ctx, identifier)
		if err == nil && !complete {
			err = errors.New("some linked blocks are still missing after the download")
		}
	}
	if err != nil {
		result.Error = err.Error()
	} else {
		result.State = "fetched"
	}
	return result
}
