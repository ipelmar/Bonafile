package project

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
)

type PatchInfo struct {
	Title        string `json:"title"`
	Description  string `json:"description"`
	CommitID     string `json:"commit_id,omitempty"`
	SourceHash   string `json:"source_hash,omitempty"`
	TargetHash   string `json:"target_hash,omitempty"`
	SourceBranch string `json:"source_branch,omitempty"`
}

type LocalCommit struct {
	ID          string `json:"id"`
	Message     string `json:"message"`
	Description string `json:"description,omitempty"`
	CID         string `json:"cid,omitempty"`
	Submitted   bool   `json:"submitted"`
}

func (s *Service) PublishCommit(ctx context.Context, name, id string, chain []string) (string, error) {
	dir, unlock, err := s.project(name)
	if err != nil {
		return "", err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return "", err
	}
	if err := requireWritable(d); err != nil {
		return "", err
	}
	if !slices.Equal(d.Changes, chain) {
		return "", errors.New("update to the latest accepted history before publishing")
	}
	if len(d.Commits) == 0 || d.Commits[0].ID != id {
		return "", errors.New("publish the oldest local commit first and wait for it to be accepted")
	}
	commit := &d.Commits[0]
	if commit.CID != "" {
		return commit.CID, nil
	}
	cid, err := s.publishPatch(ctx, filepath.Join(dir, "changes", commit.ID), name, d.Changes)
	if err != nil {
		return "", err
	}
	commit.CID = cid
	if err := writeDetails(dir, d); err != nil {
		return "", err
	}
	return cid, nil
}

func (s *Service) ConfirmCommit(name, id, cid string) error {
	dir, unlock, err := s.project(name)
	if err != nil {
		return err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return err
	}
	if err := requireWritable(d); err != nil {
		return err
	}
	if len(d.Commits) == 0 || d.Commits[0].ID != id || cid == "" || d.Commits[0].CID != cid {
		return errors.New("local commit does not match the uploaded patch")
	}
	d.Commits[0].Submitted = true
	return writeDetails(dir, d)
}

// ResetLocal removes staging and pending commit references. It keeps the
// working files and saved payloads so the user can stage the changes again.
func (s *Service) ResetLocal(name string) error {
	dir, unlock, err := s.project(name)
	if err != nil {
		return err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return err
	}
	if err := requireWritable(d); err != nil {
		return err
	}
	old := d.Index
	d.Index = ""
	d.Commits = nil
	if err := writeDetails(dir, d); err != nil {
		return err
	}
	removeIndex(dir, old)
	return nil
}

// reconcileCommits recognizes the accepted prefix of the local commit queue.
func reconcileCommits(d details, changes []string) (details, []string, error) {
	if slices.Equal(d.Changes, changes) {
		return d, d.Changes, nil
	}
	if len(d.Commits) == 0 && d.Index == "" {
		return d, d.Changes, nil
	}
	if len(changes) < len(d.Changes) || !slices.Equal(changes[:len(d.Changes)], d.Changes) {
		return d, nil, errors.New("accepted history changed under local changes; return local commits and staging to unstaged before updating")
	}
	recognized := len(d.Changes)
	for _, commit := range d.Commits {
		if recognized == len(changes) {
			break
		}
		if commit.CID == "" || commit.CID != changes[recognized] {
			return d, nil, fmt.Errorf("an incoming change precedes local commit %q; return local commits and staging to unstaged before updating", commit.Message)
		}
		recognized++
	}
	d.Commits = d.Commits[recognized-len(d.Changes):]
	if recognized != len(changes) && d.Index != "" {
		return d, nil, errors.New("unstage changes before updating to incoming history")
	}
	return d, changes[:recognized], nil
}
