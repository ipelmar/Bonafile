package ipfs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
)

func (k *Kubo) HasCompleteLocal(ctx context.Context, identifier string) (bool, error) {
	present, err := k.HasLocalRoot(ctx, identifier)
	if !present || err != nil {
		return present, err
	}
	args := url.Values{"arg": {identifier}, "recursive": {"true"}, "unique": {"true"}, "offline": {"true"}}
	response, err := k.request(ctx, "refs", args, nil, "")
	if err != nil {
		if missingLocalBlock(err.Error()) {
			return false, nil
		}
		return false, err
	}
	defer response.Body.Close()
	decoder := json.NewDecoder(response.Body)
	for {
		var reference struct{ Err string }
		if err := decoder.Decode(&reference); errors.Is(err, io.EOF) {
			if failure := response.Trailer.Get("X-Stream-Error"); failure != "" {
				if missingLocalBlock(failure) {
					return false, nil
				}
				return false, errors.New(failure)
			}
			return true, nil
		} else if err != nil {
			return false, fmt.Errorf("read Kubo DAG links: %w", err)
		}
		if reference.Err != "" {
			if missingLocalBlock(reference.Err) {
				return false, nil
			}
			return false, errors.New(reference.Err)
		}
	}
}

func missingLocalBlock(message string) bool {
	message = strings.ToLower(message)
	return strings.Contains(message, "block was not found locally") ||
		strings.Contains(message, "ipld: could not find") ||
		strings.Contains(message, "block not found") ||
		strings.Contains(message, "failed to fetch all nodes")
}

func (k *Kubo) FetchDAG(ctx context.Context, identifier string) error {
	response, err := k.request(ctx, "dag/export", url.Values{"arg": {identifier}, "progress": {"false"}}, nil, "")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		return err
	}
	if failure := response.Trailer.Get("X-Stream-Error"); failure != "" {
		return errors.New(failure)
	}
	return nil
}
