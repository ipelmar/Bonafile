package storage

import (
	"context"
	"errors"
	"io"

	"github.com/ipelmar/bonafile/src/ipfs"
)

type objectBackend interface {
	Add(context.Context, string, io.Reader) (string, error)
	AddDirectory(context.Context, string) (string, error)
	Cat(context.Context, string, io.Writer) error
	CatPath(context.Context, string, string, io.Writer) error
	Links(context.Context, string, string) (map[string]string, error)
	Pin(context.Context, string) error
	Unpin(context.Context, string) error
	IsPinned(context.Context, string) (bool, error)
	HasLocalRoot(context.Context, string) (bool, error)
	HasCompleteLocal(context.Context, string) (bool, error)
	FetchDAG(context.Context, string) error
	FindProviders(context.Context, string, int) (map[string]struct{}, error)
}

type Router struct {
	stortor *Client
	ipfs    *ipfs.Kubo
}

func NewRouter(stortor *Client, kubo *ipfs.Kubo) *Router {
	return &Router{stortor: stortor, ipfs: kubo}
}

func (router *Router) backend(name string) objectBackend {
	if name == IPFS {
		return router.ipfs
	}
	return router.stortor
}

func (router *Router) Ready(ctx context.Context) error {
	switch {
	case HasBackendSelection(ctx) && SelectedBackend(ctx) == IPFS:
		return router.ipfs.Ready(ctx)
	case HasBackendSelection(ctx):
		return router.stortor.Ready(ctx)
	default:
		if err := router.stortor.Ready(ctx); err != nil {
			if ipfsErr := router.ipfs.Ready(ctx); ipfsErr != nil {
				return errors.Join(err, ipfsErr)
			}
		}
		return nil
	}
}

func (router *Router) Identity(ctx context.Context) (Identity, error) {
	if SelectedBackend(ctx) == IPFS {
		identifier, err := router.ipfs.Identity(ctx)
		return Identity{ID: identifier.ID}, err
	}
	return router.stortor.Identity(ctx)
}

func (router *Router) Add(ctx context.Context, name string, input io.Reader) (string, error) {
	return router.backend(SelectedBackend(ctx)).Add(ctx, name, input)
}

func (router *Router) AddDirectory(ctx context.Context, path string) (string, error) {
	return router.backend(SelectedBackend(ctx)).AddDirectory(ctx, path)
}

func (router *Router) AddWebDirectory(ctx context.Context, path string) (string, error) {
	return router.ipfs.AddWebDirectory(ctx, path)
}

func (router *Router) Cat(ctx context.Context, id string, output io.Writer) error {
	return router.backend(BackendForCID(id)).Cat(ctx, id, output)
}

func (router *Router) CatPath(ctx context.Context, id, name string, output io.Writer) error {
	return router.backend(BackendForCID(id)).CatPath(ctx, id, name, output)
}

func (router *Router) Links(ctx context.Context, id, name string) (map[string]string, error) {
	return router.backend(BackendForCID(id)).Links(ctx, id, name)
}

func (router *Router) Pin(ctx context.Context, id string) error {
	return router.backend(BackendForCID(id)).Pin(ctx, id)
}

func (router *Router) Unpin(ctx context.Context, id string) error {
	return router.backend(BackendForCID(id)).Unpin(ctx, id)
}

func (router *Router) IsPinned(ctx context.Context, id string) (bool, error) {
	return router.backend(BackendForCID(id)).IsPinned(ctx, id)
}

func (router *Router) HasLocalRoot(ctx context.Context, id string) (bool, error) {
	return router.backend(BackendForCID(id)).HasLocalRoot(ctx, id)
}

func (router *Router) FindProviders(ctx context.Context, id string, limit int) (map[string]struct{}, error) {
	return router.backend(BackendForCID(id)).FindProviders(ctx, id, limit)
}

// WebStorage keeps the existing IPFS web build on Kubo, including its CIDv1 roots.
func (router *Router) WebStorage() *ipfs.Kubo { return router.ipfs }
