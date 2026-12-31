package patch

import (
	"container/list"
	"sync"

	"github.com/ipfs/go-cid"
)

const (
	maxSharedManifests        = 512
	maxSharedManifestBytes    = 16 << 20
	maxCacheableManifestBytes = 1 << 20
)

type cachedManifest struct {
	cid   string
	value manifest
	size  int
}

// ManifestCache shares decoded public manifests between history readers using
// the same store. Local references and authenticated private reads stay scoped
// to one operation.
type ManifestCache struct {
	mu    sync.Mutex
	order list.List
	byCID map[string]*list.Element
	bytes int
}

func (cache *ManifestCache) get(identifier string) (manifest, bool) {
	if cache == nil {
		return manifest{}, false
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	element := cache.byCID[identifier]
	if element == nil {
		return manifest{}, false
	}
	cache.order.MoveToFront(element)
	return element.Value.(cachedManifest).value, true
}

func (cache *ManifestCache) put(identifier string, value manifest, size int) {
	if cache == nil || size > maxCacheableManifestBytes {
		return
	}
	if _, err := cid.Decode(identifier); err != nil {
		return
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if element := cache.byCID[identifier]; element != nil {
		cache.order.MoveToFront(element)
		return
	}
	if cache.byCID == nil {
		cache.byCID = make(map[string]*list.Element)
	}
	cache.byCID[identifier] = cache.order.PushFront(cachedManifest{cid: identifier, value: value, size: size})
	cache.bytes += size
	for cache.bytes > maxSharedManifestBytes || len(cache.byCID) > maxSharedManifests {
		oldest := cache.order.Back()
		entry := oldest.Value.(cachedManifest)
		cache.bytes -= entry.size
		delete(cache.byCID, entry.cid)
		cache.order.Remove(oldest)
	}
}
