package storage

import (
	"context"
	"fmt"
	"strings"

	"github.com/ipfs/go-cid"
)

const (
	StorTor = "stortor"
	IPFS    = "ipfs"
)

type backendKey struct{}

func WithBackend(ctx context.Context, backend string) (context.Context, error) {
	switch backend {
	case "":
		return ctx, nil
	case StorTor, IPFS:
		return context.WithValue(ctx, backendKey{}, backend), nil
	default:
		return nil, fmt.Errorf("unknown storage backend %q", backend)
	}
}

func SelectedBackend(ctx context.Context) string {
	backend, _ := ctx.Value(backendKey{}).(string)
	if backend == "" {
		return IPFS
	}
	return backend
}

func HasBackendSelection(ctx context.Context) bool {
	return ctx.Value(backendKey{}) != nil
}

// CIDv0 identifies Bonafile's Kubo project roots. StorTor emits CIDv1.
// This keeps the route discoverable using the existing on-chain CID field.
func BackendForCID(identifier string) string {
	if decoded, err := cid.Decode(identifier); err == nil && decoded.Version() == 0 {
		return IPFS
	}
	return StorTor
}

func WithHistoryBackend(ctx context.Context, history []string) context.Context {
	if len(history) == 0 {
		return ctx
	}
	ctx, _ = WithBackend(ctx, BackendForCID(history[0]))
	return ctx
}

func WithPrivateLabelBackend(ctx context.Context, repository string) context.Context {
	root, _, _ := strings.Cut(repository, "@")
	if identifier, ok := strings.CutPrefix(root, "private-"); ok {
		ctx, _ = WithBackend(ctx, BackendForCID(identifier))
	}
	return ctx
}
