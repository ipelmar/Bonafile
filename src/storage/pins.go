package storage

import (
	"context"
	"net/http"
)

func (client *Client) Pin(ctx context.Context, identifier string) error {
	return client.withContent(ctx, identifier, func(identifier string) error {
		return client.json(ctx, http.MethodPut, "/v1/pins/"+identifier, nil, nil)
	})
}

func (client *Client) Unpin(ctx context.Context, identifier string) error {
	canonical, err := canonicalCID(identifier)
	if err != nil {
		return err
	}
	return client.json(ctx, http.MethodDelete, "/v1/pins/"+canonical, nil, nil)
}

func (client *Client) IsPinned(ctx context.Context, identifier string) (bool, error) {
	canonical, err := canonicalCID(identifier)
	if err != nil {
		return false, err
	}
	pins, err := client.PinnedCIDs(ctx)
	_, pinned := pins[canonical]
	return pinned, err
}

func (client *Client) PinnedCIDs(ctx context.Context) (map[string]struct{}, error) {
	var result struct {
		Pins []string `json:"pins"`
	}
	if err := client.json(ctx, http.MethodGet, "/v1/pins", nil, &result); err != nil {
		return nil, err
	}
	pins := make(map[string]struct{}, len(result.Pins))
	for _, identifier := range result.Pins {
		pins[identifier] = struct{}{}
	}
	return pins, nil
}

func (client *Client) HasLocalRoot(ctx context.Context, identifier string) (bool, error) {
	canonical, err := canonicalCID(identifier)
	if err != nil {
		return false, err
	}
	err = client.json(ctx, http.MethodHead, "/v1/blocks/"+canonical, nil, nil)
	if isMissing(err) {
		return false, nil
	}
	return err == nil, err
}

func (client *Client) FindProviders(ctx context.Context, identifier string, limit int) (map[string]struct{}, error) {
	canonical, err := canonicalCID(identifier)
	if err != nil {
		return nil, err
	}
	var identifiers []string
	if err := client.json(ctx, http.MethodGet, "/v1/providers/"+canonical, nil, &identifiers); err != nil {
		return nil, err
	}
	providers := make(map[string]struct{})
	for _, peerID := range identifiers {
		providers[peerID] = struct{}{}
		if limit > 0 && len(providers) >= limit {
			break
		}
	}
	return providers, nil
}
