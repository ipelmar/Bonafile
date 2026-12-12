package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	WebApp        = "webapp"
	projectPrefix = "project:"
)

type LocalProjects interface {
	Projects() ([]string, error)
	SeedCIDs(string) ([]string, error)
}

type selections struct {
	WebApp   bool                `json:"webapp"`
	Projects map[string][]string `json:"projects"`
	Orphaned []string            `json:"orphaned_unpins,omitempty"`
}

func selectionsPath() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate Bonafile configuration directory: %w", err)
	}
	return filepath.Join(config, "bonafile", "seeding.json"), nil
}

func loadSelections(path string) (selections, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return selections{Projects: map[string][]string{}}, nil
	}
	if err != nil {
		return selections{}, err
	}
	var result selections
	if err := json.Unmarshal(data, &result); err != nil {
		return selections{}, fmt.Errorf("read IPFS seeding selections: %w", err)
	}
	if result.Projects == nil {
		result.Projects = map[string][]string{}
	}
	return result, nil
}

func saveSelections(path string, state selections) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0600); err != nil {
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}

func seedingEnabled(state selections) bool {
	if state.WebApp || len(state.Orphaned) > 0 {
		return true
	}
	for _, cids := range state.Projects {
		if len(cids) > 0 {
			return true
		}
	}
	return false
}

func projectSelectionName(name string) (string, bool) {
	if !strings.HasPrefix(name, projectPrefix) {
		return "", false
	}
	projectName := strings.TrimPrefix(name, projectPrefix)
	return projectName, projectName != ""
}

func uniqueCIDs(values ...[]string) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0)
	for _, group := range values {
		for _, cid := range group {
			if cid == "" {
				continue
			}
			if _, exists := seen[cid]; exists {
				continue
			}
			seen[cid] = struct{}{}
			result = append(result, cid)
		}
	}
	return result
}

func selectedProjectCIDs(projects LocalProjects, state selections, except string) []string {
	var groups [][]string
	for name, cids := range state.Projects {
		if len(cids) == 0 || name == except {
			continue
		}
		groups = append(groups, cids)
		if projects != nil {
			current, err := projects.SeedCIDs(name)
			if err == nil {
				groups = append(groups, current)
			}
		}
	}
	return uniqueCIDs(groups...)
}
