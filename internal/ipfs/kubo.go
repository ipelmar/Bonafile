// Package ipfs implements the Kubo storage operations used by Bonafile.
package ipfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type Kubo struct {
	base   url.URL
	client *http.Client
}

func NewKubo(endpoint string, client *http.Client) (*Kubo, error) {
	base, err := url.Parse(endpoint)
	if err != nil || base.Hostname() == "" ||
		(base.Scheme != "http" && base.Scheme != "https") ||
		base.RawQuery != "" || base.ForceQuery || base.Fragment != "" || base.User != nil {
		return nil, errors.New("IPFS endpoint must be an HTTP(S) URL without credentials, query, or fragment")
	}
	if client == nil {
		client = http.DefaultClient
	}
	return &Kubo{base: *base, client: client}, nil
}

func (k *Kubo) request(ctx context.Context, method string, args url.Values, body io.Reader, contentType string) (*http.Response, error) {
	endpoint := k.base.JoinPath("api", "v0", method)
	endpoint.RawQuery = args.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := k.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Kubo %s: %w", method, err)
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("Kubo %s returned %s: %s", method, resp.Status, strings.TrimSpace(string(detail)))
	}
	return resp, nil
}

// Ready checks that the configured Kubo HTTP API is accepting requests.
func (k *Kubo) Ready(ctx context.Context) error {
	resp, err := k.request(ctx, "version", nil, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}

// Shutdown requests that a local Kubo daemon stop.
func (k *Kubo) Shutdown(ctx context.Context) error {
	resp, err := k.request(ctx, "shutdown", nil, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}

// Kubo validates the binary CID. Require a single alphanumeric token so the
// argument cannot be interpreted as an IPFS path or an IPNS name.
func validCIDToken(value string) bool {
	if value == "" {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
