package storage

import (
	"context"
	"errors"
	"net/http"
)

func (client *Client) HasCompleteLocal(ctx context.Context, identifier string) (bool, error) {
	identifier, err := canonicalCID(identifier)
	if err != nil {
		return false, err
	}
	response, err := client.request(ctx, http.MethodHead, "/v1/blocks/"+identifier+"?complete=true", nil)
	if isMissing(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	if response.Header.Get("X-StorTor-Complete-Check") != "1" {
		return false, errors.New("update StorTor to check complete local history")
	}
	return true, nil
}

func (client *Client) FetchDAG(ctx context.Context, identifier string) error {
	identifier, err := canonicalCID(identifier)
	if err != nil {
		return err
	}
	return client.fetch(ctx, identifier)
}

type ReplicaObservation struct {
	Confirmed  int
	Incomplete bool
}

func (router *Router) ConfirmRemoteCopies(ctx context.Context, identifier, localPeerID string) (*ReplicaObservation, error) {
	if BackendForCID(identifier) != StorTor {
		return nil, nil
	}
	if localPeerID == "" {
		return nil, errors.New("local Bettor ID unavailable")
	}
	identifier, err := canonicalCID(identifier)
	if err != nil {
		return nil, err
	}
	var result struct {
		Replicas []struct {
			PeerID string `json:"bettor_peer_id"`
			Online bool   `json:"online"`
			Pinned bool   `json:"pinned"`
			Error  string `json:"error"`
		} `json:"replicas"`
	}
	if err := router.stortor.json(ctx, http.MethodGet, "/v1/replicas/"+identifier, nil, &result); err != nil {
		return nil, err
	}
	observation := &ReplicaObservation{}
	for _, replica := range result.Replicas {
		if replica.PeerID == localPeerID {
			continue
		}
		if !replica.Online || replica.Error != "" {
			observation.Incomplete = true
		} else if replica.Pinned {
			observation.Confirmed++
		}
	}
	return observation, nil
}

func (router *Router) HasCompleteLocal(ctx context.Context, identifier string) (bool, error) {
	return router.backend(BackendForCID(identifier)).HasCompleteLocal(ctx, identifier)
}

func (router *Router) FetchDAG(ctx context.Context, identifier string) error {
	return router.backend(BackendForCID(identifier)).FetchDAG(ctx, identifier)
}
