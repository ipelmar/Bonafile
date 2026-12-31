package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

func (client *Client) Add(ctx context.Context, _ string, source io.Reader) (string, error) {
	// StorTor imports from the shared local filesystem. Spool to a private
	// file so reader errors cannot publish a truncated object.
	file, err := os.CreateTemp("", "bonafile-stortor-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, copyErr := io.Copy(file, contextReader{ctx: ctx, source: source})
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return "", err
	}
	return client.importPath(ctx, file.Name(), true)
}

type contextReader struct {
	ctx    context.Context
	source io.Reader
}

func (reader contextReader) Read(destination []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	return reader.source.Read(destination)
}

func (client *Client) AddDirectory(ctx context.Context, directory string) (string, error) {
	return client.importPath(ctx, directory, true)
}

func (client *Client) AddWebDirectory(ctx context.Context, directory string) (string, error) {
	index, err := os.Stat(filepath.Join(directory, "index.html"))
	if err != nil {
		return "", fmt.Errorf("read web build index.html: %w", err)
	}
	if !index.Mode().IsRegular() {
		return "", errors.New("web build index.html must be a regular file")
	}
	return client.importPath(ctx, directory, false)
}

func (client *Client) importPath(ctx context.Context, path string, pin bool) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	var result struct {
		CID string `json:"cid"`
	}
	input := struct {
		Path string `json:"path"`
		Pin  bool   `json:"pin"`
	}{absolute, pin}
	if err := client.json(ctx, http.MethodPost, "/v1/import", input, &result); err != nil {
		return "", err
	}
	return canonicalCID(result.CID)
}
