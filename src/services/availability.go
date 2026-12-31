package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/ipelmar/bonafile/src/chain"
	"github.com/ipelmar/bonafile/src/storage"
)

const (
	AvailabilityPageSize      = 8
	providerLookupLimit       = 20
	providerLookupTimeout     = 5 * time.Second
	chainProjectLookupTimeout = 2 * time.Second
)

type AvailabilityStorage interface {
	Identity(context.Context) (storage.Identity, error)
	IsPinned(context.Context, string) (bool, error)
	HasLocalRoot(context.Context, string) (bool, error)
	FindProviders(context.Context, string, int) (map[string]struct{}, error)
}

type ObjectAvailability struct {
	CID          string `json:"cid"`
	Pinned       *bool  `json:"pinned"`
	LocalRoot    *bool  `json:"localRoot"`
	Providers    *int   `json:"providers"`
	Partial      bool   `json:"partial,omitempty"`
	SelfProvider bool   `json:"selfProvider,omitempty"`
}

type Availability struct {
	PeerID  string               `json:"peerId"`
	Objects []ObjectAvailability `json:"objects"`
}

// InspectAvailability reports observed local roots and optional routing records.
// It never pins, downloads, or changes the selected service's state.
func InspectAvailability(ctx context.Context, backendStorage AvailabilityStorage, cids []string, lookup bool) (Availability, error) {
	if len(cids) > AvailabilityPageSize {
		return Availability{}, fmt.Errorf("check up to %d objects at a time", AvailabilityPageSize)
	}
	localCtx, cancel := context.WithTimeout(ctx, serviceStatusProbeTimeout)
	defer cancel()
	identities := make(map[string]string)
	for _, identifier := range cids {
		backend := storage.BackendForCID(identifier)
		if _, checked := identities[backend]; !checked {
			probe, _ := storage.WithBackend(localCtx, backend)
			identity, _ := backendStorage.Identity(probe)
			identities[backend] = identity.ID
		}
	}
	result := Availability{Objects: make([]ObjectAvailability, len(cids))}
	if len(cids) != 0 {
		result.PeerID = identities[storage.BackendForCID(cids[0])]
	}
	var group sync.WaitGroup
	for i, cid := range cids {
		group.Go(func() {
			row := ObjectAvailability{CID: cid}
			probe, stop := context.WithTimeout(ctx, serviceStatusProbeTimeout)
			if pinned, err := backendStorage.IsPinned(probe, cid); err == nil {
				row.Pinned = &pinned
			}
			if local, err := backendStorage.HasLocalRoot(probe, cid); err == nil {
				row.LocalRoot = &local
			}
			stop()
			if lookup {
				search, stop := context.WithTimeout(ctx, providerLookupTimeout)
				peers, err := backendStorage.FindProviders(search, cid, providerLookupLimit)
				stop()
				_, row.SelfProvider = peers[identities[storage.BackendForCID(cid)]]
				count := len(peers)
				if row.SelfProvider {
					count--
				}
				row.Partial = err != nil || len(peers) >= providerLookupLimit
				if err == nil || len(peers) > 0 {
					row.Providers = &count
				}
			}
			result.Objects[i] = row
		})
	}
	group.Wait()
	return result, nil
}

func (c *Controller) Inspect(ctx context.Context, cids []string, providers bool) (Availability, error) {
	storage, ok := c.storage.(AvailabilityStorage)
	if !ok {
		return Availability{}, errors.New("project storage availability checks are unavailable")
	}
	return InspectAvailability(ctx, storage, cids, providers)
}

// InspectionCIDs includes published local objects and, when reachable, the
// current accepted chain history. History can advance beyond the checkout.
func (c *Controller) InspectionCIDs(ctx context.Context, name string) ([]string, string, error) {
	if name == Service {
		return nil, "", nil
	}
	if name == WebApp {
		cid, err := c.site.CurrentCID()
		return uniqueCIDs([]string{cid}), "", err
	}
	projectName, ok := projectSelectionName(name)
	if !ok || c.projects == nil {
		return nil, "", errors.New("no project history for this service")
	}
	local, localErr := c.projects.SeedCIDs(projectName)
	if c.options.ChainManifest != "" {
		probe, stop := context.WithTimeout(ctx, chainProjectLookupTimeout)
		defer stop()
		accepted, err := chain.AcceptedChanges(probe, c.options.ChainManifest, c.options.ChainEndpoint, projectName, http.DefaultClient)
		if err == nil {
			return uniqueCIDs(accepted, local), "", nil
		}
	}
	return uniqueCIDs(local), "Showing local history. Current chain history could not be checked.", localErr
}
