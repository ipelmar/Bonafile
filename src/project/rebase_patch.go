package project

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/ipelmar/bonafile/src/patch"
)

type RebaseProposal struct {
	CID       string   `json:"cid"`
	Branch    string   `json:"branch"`
	Onto      string   `json:"onto"`
	Original  []string `json:"original"`
	Base      []string `json:"base"`
	Rewritten []string `json:"rewritten"`
}

func writeReplay(ctx context.Context, dir, workspace string, h *patch.History, before, after patch.Tree, info PatchInfo, choices map[string]string) (LocalCommit, error) {
	var result LocalCommit
	path, err := os.MkdirTemp(filepath.Join(dir, "changes"), "commit-")
	if err != nil {
		return result, err
	}
	info.CommitID = filepath.Base(path)
	err = h.CreateFromConcurrent(ctx, path, before, after, func(name string, out io.Writer) error {
		for conflict, choice := range choices {
			if choice == "manual" && patch.Within(name, conflict) {
				file, err := os.OpenInRoot(workspace, filepath.FromSlash(name))
				if err != nil {
					return err
				}
				defer file.Close()
				_, err = io.Copy(out, file)
				return err
			}
		}
		return h.Write(ctx, name, after.Files[name], out)
	})
	if err == nil {
		err = writePatchInfo(path, info)
	}
	if err != nil {
		os.RemoveAll(path)
		return result, err
	}
	return LocalCommit{ID: info.CommitID, Message: info.Title, Description: info.Description}, nil
}

func (s *Service) prepareRebase(ctx context.Context, dir string, d details, h *patch.History) (*RebaseProposal, error) {
	r := d.Rebase
	p := &RebaseProposal{Branch: d.Name, Onto: r.Onto, Original: r.Original.Changes, Base: d.Changes, Rewritten: []string{}}
	for i := range r.Published {
		c := &d.Commits[i]
		if c.CID == "" {
			cid, err := s.publishPatch(ctx, filepath.Join(dir, "changes", c.ID), d.Name, d.Changes)
			if err != nil {
				return nil, err
			}
			c.CID = cid
		}
		p.Rewritten = append(p.Rewritten, c.CID)
	}
	if r.Proposal != "" {
		p.CID = r.Proposal
		return p, nil
	}
	before, err := h.Load(ctx, p.Original)
	if err != nil {
		return nil, err
	}
	after, err := h.Load(ctx, slices.Concat(p.Base, p.Rewritten))
	if err != nil {
		return nil, err
	}
	temp, err := os.MkdirTemp(dir, ".proposal-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)
	if err = h.CreateFromConcurrent(ctx, temp, before, after, func(name string, w io.Writer) error { return h.Write(ctx, name, after.Files[name], w) }); err != nil {
		return nil, err
	}
	info := PatchInfo{
		Title:        fmt.Sprintf("Rebase %s onto %s", d.Name, r.Onto),
		SourceBranch: r.Onto,
		Description:  fmt.Sprintf("Replay %d accepted commits onto %s", r.Published, p.Base[len(p.Base)-1]),
		CommitID:     p.Original[len(p.Original)-1],
	}
	// Distinguish plans with identical net diffs but different intermediate patches.
	if len(p.Rewritten) > 0 {
		info.CommitID = p.Rewritten[len(p.Rewritten)-1]
	}
	if err = writePatchInfo(temp, info); err != nil {
		return nil, err
	}
	p.CID, err = s.publishPatch(ctx, temp, d.Name, d.Changes)
	return p, err
}
