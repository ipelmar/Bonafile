package ipfs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
)

const maxDirectoryListingBytes = 32 << 20

// Cat streams the file identified by cid into destination.
func (k *Kubo) Cat(ctx context.Context, cid string, destination io.Writer) error {
	if !validCIDToken(cid) {
		return errors.New("expected a bare IPFS content identifier")
	}
	return k.cat(ctx, "/ipfs/"+cid, destination)
}

func (k *Kubo) CatPath(ctx context.Context, cid, name string, destination io.Writer) error {
	if !validCIDToken(cid) || !fs.ValidPath(name) || name == "." {
		return errors.New("invalid IPFS file path")
	}
	return k.cat(ctx, "/ipfs/"+cid+"/"+name, destination)
}

func (k *Kubo) cat(ctx context.Context, path string, destination io.Writer) error {
	resp, err := k.request(ctx, "cat", url.Values{"arg": {path}}, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if _, err := io.Copy(destination, resp.Body); err != nil {
		return fmt.Errorf("stream IPFS file: %w", err)
	}
	if failure := resp.Trailer.Get("X-Stream-Error"); failure != "" {
		return fmt.Errorf("Kubo cat: %s", failure)
	}
	return nil
}

// Links returns the immediate UnixFS directory entries.
func (k *Kubo) Links(ctx context.Context, cid, directory string) (map[string]string, error) {
	if !validCIDToken(cid) || !fs.ValidPath(directory) {
		return nil, errors.New("invalid IPFS directory path")
	}
	arg := "/ipfs/" + cid
	if directory != "." {
		arg += "/" + directory
	}
	resp, err := k.request(ctx, "ls", url.Values{"arg": {arg}, "resolve-type": {"false"}}, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var result struct {
		Objects []struct{ Links []struct{ Name, Hash string } }
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxDirectoryListingBytes)).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode Kubo directory: %w", err)
	}
	if len(result.Objects) != 1 {
		return nil, errors.New("Kubo did not return a directory listing")
	}
	links := make(map[string]string)
	for _, entry := range result.Objects[0].Links {
		if !validCIDToken(entry.Hash) {
			return nil, errors.New("Kubo returned an invalid link CID")
		}
		links[entry.Name] = entry.Hash
	}
	return links, nil
}
