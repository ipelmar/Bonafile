package patch

import (
	"context"
	"strings"
	"sync"
)

const (
	maxHistoryPayloadCacheEntries = 256
	maxHistoryPayloadCacheBytes   = 32 << 20
	maxHistoryPayloadCacheEntry   = 1 << 20
)

type historyPayloadCache struct {
	mu      sync.RWMutex
	content map[string]string
	pending map[string]*pendingPayload
	bytes   int
}

type pendingPayload struct {
	ready chan struct{}
	data  string
	err   error
}

func (h *History) readPayload(ctx context.Context, part *payload) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	cache := h.payloads
	key := part.cid + "\x00" + part.name
	cache.mu.RLock()
	data, ok := cache.content[key]
	cache.mu.RUnlock()
	if ok {
		return data, nil
	}

	cache.mu.Lock()
	if data, ok := cache.content[key]; ok {
		cache.mu.Unlock()
		return data, nil
	}
	if pending := cache.pending[key]; pending != nil {
		cache.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-pending.ready:
			return pending.data, pending.err
		}
	}
	if cache.pending == nil {
		cache.pending = make(map[string]*pendingPayload)
	}
	pending := &pendingPayload{ready: make(chan struct{})}
	cache.pending[key] = pending
	cache.mu.Unlock()

	var payloadText strings.Builder
	pending.err = h.store.CatPath(ctx, part.cid, "changes/"+part.name, &limitedBuffer{destination: &payloadText, remaining: maxPatchPayloadBytes})
	if pending.err == nil {
		pending.data = payloadText.String()
	}
	cache.mu.Lock()
	delete(cache.pending, key)
	if pending.err == nil {
		cache.remember(key, pending.data)
	}
	close(pending.ready)
	cache.mu.Unlock()
	return pending.data, pending.err
}

func (cache *historyPayloadCache) remember(key string, content string) {
	if len(content) > maxHistoryPayloadCacheEntry || len(cache.content) >= maxHistoryPayloadCacheEntries || cache.bytes+len(content) > maxHistoryPayloadCacheBytes {
		return
	}
	if cache.content == nil {
		cache.content = make(map[string]string)
	}
	cache.content[key] = content
	cache.bytes += len(content)
}
