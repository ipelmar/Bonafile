// Package site publishes and locally manages the Bonafile browser application.
package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Storage interface {
	AddWebDirectory(context.Context, string) (string, error)
	Pin(context.Context, string) error
	Unpin(context.Context, string) error
	IsPinned(context.Context, string) (bool, error)
}

type Service struct {
	storage Storage
	path    string
}

type state struct {
	CID string `json:"cid"`
}

func New(storage Storage) (*Service, error) {
	if storage == nil {
		return nil, errors.New("IPFS storage is required")
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("locate Bonafile configuration directory: %w", err)
	}
	return &Service{storage: storage, path: filepath.Join(config, "bonafile", "web.json")}, nil
}

func (s *Service) Publish(ctx context.Context, directory string) (string, error) {
	previous, err := s.load()
	if err != nil {
		return "", err
	}
	cid, err := s.storage.AddWebDirectory(ctx, directory)
	if err != nil {
		return "", err
	}
	if err := s.save(state{CID: cid}); err != nil {
		return "", fmt.Errorf("web app was pinned as %s but its CID could not be saved: %w", cid, err)
	}
	if previous.CID != "" && previous.CID != cid {
		if pinned, err := s.storage.IsPinned(ctx, previous.CID); err != nil {
			return cid, fmt.Errorf("published %s but could not check the previous web app pin: %w", cid, err)
		} else if pinned {
			if err := s.storage.Unpin(ctx, previous.CID); err != nil {
				return cid, fmt.Errorf("published %s but could not remove the previous web app pin: %w", cid, err)
			}
		}
	}
	return cid, nil
}

func (s *Service) Support(ctx context.Context, enabled bool) (string, error) {
	current, err := s.load()
	if err != nil {
		return "", err
	}
	if current.CID == "" {
		return "", errors.New("no web app has been published; run `bonafile web publish <build-directory>` first")
	}
	pinned, err := s.storage.IsPinned(ctx, current.CID)
	if err != nil {
		return "", err
	}
	if pinned == enabled {
		return current.CID, nil
	}
	if enabled {
		err = s.storage.Pin(ctx, current.CID)
	} else {
		err = s.storage.Unpin(ctx, current.CID)
	}
	if err != nil {
		return "", err
	}
	return current.CID, nil
}

func (s *Service) Status(ctx context.Context) (string, bool, error) {
	cid, err := s.CurrentCID()
	if err != nil {
		return "", false, err
	}
	if cid == "" {
		return "", false, nil
	}
	pinned, err := s.storage.IsPinned(ctx, cid)
	return cid, pinned, err
}

func (s *Service) CurrentCID() (string, error) {
	current, err := s.load()
	if err != nil {
		return "", err
	}
	return current.CID, nil
}

func (s *Service) load() (state, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return state{}, nil
	}
	if err != nil {
		return state{}, err
	}
	var current state
	if err := json.Unmarshal(data, &current); err != nil {
		return state{}, fmt.Errorf("read Bonafile web app state: %w", err)
	}
	current.CID = strings.TrimSpace(current.CID)
	return current, nil
}

func (s *Service) save(current state) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return err
	}
	temporary := s.path + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0600); err != nil {
		return err
	}
	if err := os.Rename(temporary, s.path); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}
