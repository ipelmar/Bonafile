// Package storage connects Bonafile to the local StorTor daemon.
package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ipfs/go-cid"
)

type Client struct {
	socketPath string
	http       *http.Client
}

func DefaultSocket() string {
	root := os.Getenv("STORTOR_PATH")
	if root == "" {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, ".local", "share", "stortor")
	}
	return filepath.Join(root, "control", "stortor.sock")
}

func New(socketPath string) (*Client, error) {
	if !filepath.IsAbs(socketPath) {
		return nil, errors.New("StorTor socket must be an absolute Unix socket path")
	}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
		},
	}
	return &Client{socketPath: socketPath, http: &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

type responseError struct {
	status  int
	message string
}

func (err *responseError) Error() string {
	return fmt.Sprintf("StorTor API HTTP %d: %s", err.status, err.message)
}

func isMissing(err error) bool {
	var failure *responseError
	return errors.As(err, &failure) && failure.status == http.StatusNotFound
}

func (client *Client) request(ctx context.Context, method, path string, input any) (*http.Response, error) {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://stortor.local"+path, body)
	if err != nil {
		return nil, err
	}
	response, err := client.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("StorTor socket %s: %w", client.socketPath, err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		defer response.Body.Close()
		description, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, &responseError{response.StatusCode, strings.TrimSpace(string(description))}
	}
	return response, nil
}

func (client *Client) json(ctx context.Context, method, path string, input, output any) error {
	response, err := client.request(ctx, method, path, input)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if output == nil {
		_, err := io.Copy(io.Discard, response.Body)
		return err
	}
	return json.NewDecoder(io.LimitReader(response.Body, 32<<20)).Decode(output)
}

type daemonStatus struct {
	DirectoryAPI bool   `json:"directory_api"`
	PeerID       string `json:"bettor_peer_id"`
}

func (client *Client) status(ctx context.Context) (daemonStatus, error) {
	var status daemonStatus
	err := client.json(ctx, http.MethodGet, "/v1/status", nil, &status)
	if err == nil && !status.DirectoryAPI {
		err = errors.New("upgrade StorTor to a build with the directory API")
	}
	return status, err
}

func (client *Client) Ready(ctx context.Context) error {
	_, err := client.status(ctx)
	return err
}

type Identity struct{ ID string }

func (client *Client) Identity(ctx context.Context) (Identity, error) {
	status, err := client.status(ctx)
	if err == nil && status.PeerID == "" {
		err = errors.New("StorTor cannot reach its Bettor node")
	}
	return Identity{ID: status.PeerID}, err
}

func canonicalCID(identifier string) (string, error) {
	decoded, err := cid.Decode(identifier)
	if err != nil {
		return "", fmt.Errorf("invalid CID %q: %w", identifier, err)
	}
	return decoded.String(), nil
}
