package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

func (client *Client) Cat(ctx context.Context, identifier string, destination io.Writer) error {
	return client.CatPath(ctx, identifier, ".", destination)
}

func (client *Client) CatPath(ctx context.Context, root, path string, destination io.Writer) error {
	return client.withContent(ctx, root, func(identifier string) error {
		identifier, err := client.resolve(ctx, identifier, path)
		if err != nil {
			return err
		}
		response, err := client.request(ctx, http.MethodGet, "/v1/files/"+identifier+"?complete=true", nil)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		_, err = io.Copy(destination, response.Body)
		return err
	})
}

func (client *Client) Links(ctx context.Context, root, path string) (map[string]string, error) {
	var links map[string]string
	err := client.withContent(ctx, root, func(identifier string) error {
		identifier, err := client.resolve(ctx, identifier, path)
		if err != nil {
			return err
		}
		links, err = client.links(ctx, identifier)
		return err
	})
	return links, err
}

func (client *Client) resolve(ctx context.Context, identifier, path string) (string, error) {
	if !fs.ValidPath(path) {
		return "", errors.New("invalid UnixFS path")
	}
	if path == "." {
		return identifier, nil
	}
	for _, name := range strings.Split(path, "/") {
		links, err := client.links(ctx, identifier)
		if err != nil {
			return "", err
		}
		child, ok := links[name]
		if !ok {
			return "", fmt.Errorf("%s: %w", path, fs.ErrNotExist)
		}
		identifier, err = canonicalCID(child)
		if err != nil {
			return "", err
		}
	}
	return identifier, nil
}

func (client *Client) links(ctx context.Context, identifier string) (map[string]string, error) {
	var result map[string]string
	err := client.json(ctx, http.MethodGet, "/v1/directories/"+identifier, nil, &result)
	return result, err
}

func (client *Client) withContent(ctx context.Context, root string, read func(string) error) error {
	identifier, err := canonicalCID(root)
	if err != nil {
		return err
	}
	if err := read(identifier); !isMissing(err) {
		return err
	}
	if err := client.fetch(ctx, identifier); err != nil {
		return err
	}
	return read(identifier)
}

type transfer struct {
	State string `json:"state"`
	Error string `json:"error"`
}

func (client *Client) fetch(ctx context.Context, identifier string) error {
	var progress transfer
	if err := client.json(ctx, http.MethodPost, "/v1/fetch", map[string]string{"cid": identifier}, &progress); err != nil {
		return err
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		switch progress.State {
		case "complete":
			return nil
		case "queued", "running":
		case "failed", "paused":
			return fmt.Errorf("StorTor transfer %s for %s: %s", progress.State, identifier, progress.Error)
		default:
			return fmt.Errorf("unknown StorTor transfer state %q", progress.State)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		if err := client.json(ctx, http.MethodGet, "/v1/transfers/"+identifier, nil, &progress); err != nil {
			return err
		}
	}
}
