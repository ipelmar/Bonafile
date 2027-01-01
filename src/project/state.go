package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ipelmar/bonafile/src/patch"
)

type details struct {
	Rebase  *rebaseState  `json:"rebase,omitempty"`
	Reflog  []Revision    `json:"reflog,omitempty"`
	Name    string        `json:"project-name"`
	Path    string        `json:"project-path"`
	Changes []string      `json:"project-changes"`
	Hidden  []string      `json:"hidden_local_changes"`
	Index   string        `json:"staged_index,omitempty"`
	Commits []LocalCommit `json:"local_commits,omitempty"`
}

func (s *Service) lockProject(name string) (string, func(), error) {
	if err := patch.Name(name); err != nil || strings.HasPrefix(name, ".") {
		return "", nil, fmt.Errorf("invalid project name %q", name)
	}
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(name)))
	mu := &s.locks[h.Sum32()%uint32(len(s.locks))]
	mu.Lock()
	dir := filepath.Join(s.dir, name)
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		mu.Unlock()
		return "", nil, fmt.Errorf("invalid project state directory %q", name)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		mu.Unlock()
		return "", nil, err
	}
	return dir, mu.Unlock, nil
}

func (s *Service) lockProjects(first, second string) (func(), error) {
	index := func(name string) (uint32, error) {
		if err := patch.Name(name); err != nil || strings.HasPrefix(name, ".") {
			return 0, fmt.Errorf("invalid project name %q", name)
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(strings.ToLower(name)))
		return h.Sum32() % uint32(len(s.locks)), nil
	}
	a, err := index(first)
	if err != nil {
		return nil, err
	}
	b, err := index(second)
	if err != nil {
		return nil, err
	}
	if b < a {
		a, b = b, a
	}
	s.locks[a].Lock()
	if b != a {
		s.locks[b].Lock()
	}
	return func() {
		if b != a {
			s.locks[b].Unlock()
		}
		s.locks[a].Unlock()
	}, nil
}

func (s *Service) project(name string) (string, func(), error) {
	dir, unlock, err := s.lockProject(name)
	if err != nil {
		return "", nil, err
	}
	state, err := s.checkoutState(dir)
	if err != nil {
		unlock()
		return "", nil, err
	}
	return state, unlock, nil
}

func readDetails(dir string) (details, error) {
	if err := recoverUpdate(dir); err != nil {
		return details{}, err
	}
	var result details
	data, err := os.ReadFile(filepath.Join(dir, "project_details.json"))
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(data, &result)
	if filepath.Base(dir) == ".patches" {
		result.Path = filepath.Dir(dir)
	}
	return result, err
}

func writeDetails(dir string, d details) error {
	return writeStateFile(dir, "project_details.json", d)
}

func requireWritable(d details) error {
	if d.Rebase != nil {
		return errors.New("rebase in progress; use bonafile rebase --status, --continue or --abort")
	}
	return requireActiveCheckout(d)
}

func requireActiveCheckout(d details) error {
	data, err := os.ReadFile(filepath.Join(d.Path, ".patches", "HEAD.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var head struct {
		Branch string `json:"branch"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	if head.Branch != "" && head.Branch != d.Name {
		return fmt.Errorf("branch %q is not checked out here; switch to it before changing files", d.Name)
	}
	return nil
}

func writeStateFile(dir, name string, value any) error {
	tmp, err := os.CreateTemp(dir, ".state-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(value)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

func (s *Service) Projects() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	result := []string{}
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			dir := filepath.Join(s.dir, entry.Name())
			for _, marker := range []string{"checkout.json", "project_details.json"} {
				if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
					result = append(result, entry.Name())
					break
				}
			}
		}
	}
	return result, nil
}

// SeedCIDs returns the accepted history and locally published commit objects
// for a checkout, without loading their contents from IPFS.
func (s *Service) SeedCIDs(name string) ([]string, error) {
	dir, unlock, err := s.project(name)
	if err != nil {
		return nil, err
	}
	defer unlock()
	details, err := readDetails(dir)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(details.Changes)+len(details.Commits))
	result := make([]string, 0, len(details.Changes)+len(details.Commits))
	appendCID := func(cid string) {
		if cid == "" {
			return
		}
		if _, ok := seen[cid]; ok {
			return
		}
		seen[cid] = struct{}{}
		result = append(result, cid)
	}
	if r := details.Rebase; r != nil {
		for _, cid := range r.Original.Changes {
			appendCID(cid)
		}
		appendCID(r.Proposal)
	}
	if IsPrivate(details.Name) {
		root, branch, _ := strings.Cut(details.Name, "@")
		appendCID(strings.TrimPrefix(root, privatePrefix))
		appendCID(branch)
	}
	for _, cid := range details.Changes {
		appendCID(cid)
	}
	for _, commit := range details.Commits {
		appendCID(commit.CID)
	}
	return result, nil
}

// WorkspacePaths returns the local checkout roots associated with registered
// projects. Branches that share a workspace are returned as separate entries.
func (s *Service) WorkspacePaths() ([]WorkspacePath, error) {
	names, err := s.Projects()
	if err != nil {
		return nil, err
	}
	workspaces := make([]WorkspacePath, 0, len(names))
	for _, name := range names {
		state, unlock, err := s.project(name)
		if err != nil {
			continue
		}
		details, readErr := readDetails(state)
		unlock()
		if readErr != nil || details.Path == "" {
			continue
		}
		workspaces = append(workspaces, WorkspacePath{Name: name, Path: details.Path})
	}
	return workspaces, nil
}

type WorkspacePath struct {
	Name string
	Path string
}

func (s *Service) Check(name string, changes []string) (int, error) {
	dir, unlock, err := s.project(name)
	if err != nil {
		return 0, err
	}
	defer unlock()
	d, err := readDetails(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Untracked, nil
	}
	if err != nil {
		return 0, err
	}
	if slices.Equal(changes, d.Changes) {
		return Current, nil
	}
	return Outdated, nil
}
