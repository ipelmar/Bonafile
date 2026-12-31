package project

import (
	"context"
	"slices"
	"sync"

	"github.com/ipelmar/bonafile/src/patch"
	"github.com/ipfs/go-cid"
)

func (s *Service) newHistory(ctx context.Context, store patch.Store) *patch.History {
	if _, private := privateKeyFrom(ctx); private {
		return patch.NewHistory(store)
	}
	return patch.NewHistoryWithCache(store, &s.manifests)
}

type browseTreeCache struct {
	mu      sync.Mutex
	changes []string
	tree    patch.Tree
}

// A directory listing and its subsequent file previews usually share the
// same immutable public history. Cache one bounded tree for those readers.
func (s *Service) loadBrowseTree(ctx context.Context, history *patch.History, changes []string) (patch.Tree, error) {
	if err := ctx.Err(); err != nil {
		return patch.Tree{}, err
	}
	if _, private := privateKeyFrom(ctx); private || len(changes) == 0 || len(changes) > 4096 {
		return history.Load(ctx, changes)
	}
	cache := &s.browseCache
	cache.mu.Lock()
	if slices.Equal(cache.changes, changes) {
		tree := cache.tree
		cache.mu.Unlock()
		return tree, nil
	}
	cache.mu.Unlock()

	tree, err := history.Load(ctx, changes)
	if err != nil || tree.HistoryEntries() > 25000 {
		return tree, err
	}
	for _, identifier := range changes {
		if _, err := cid.Decode(identifier); err != nil {
			return tree, nil
		}
	}
	cache.mu.Lock()
	cache.changes, cache.tree = slices.Clone(changes), tree
	cache.mu.Unlock()
	return tree, nil
}
