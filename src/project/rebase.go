package project

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ipelmar/bonafile/src/patch"
)

// Revision references immutable patch payloads. Rebase never amends them in place.
type Revision struct {
	At      time.Time     `json:"at"`
	Reason  string        `json:"reason"`
	Changes []string      `json:"changes"`
	Commits []LocalCommit `json:"commits"`
}

type RebaseProgress struct {
	Onto      string   `json:"onto"`
	Step      int      `json:"step"`
	Total     int      `json:"total"`
	Title     string   `json:"title"`
	Conflicts []string `json:"conflicts"`
	Ready     bool     `json:"ready"`
}

type rebaseState struct {
	RebaseProgress
	Original  Revision
	Common    int
	Published int
	Proposal  string
}

type RebaseRequest struct {
	Action         string
	Onto           string
	Accepted, Base []string
	Choices        map[string]string
	Revision       int
}

type RebaseResult struct {
	Progress *RebaseProgress `json:"progress,omitempty"`
	Log      []Revision      `json:"log,omitempty"`
	Proposal *RebaseProposal `json:"proposal,omitempty"`
	CanStart bool            `json:"can_start,omitempty"`
	Preview  []string        `json:"preview,omitempty"`
	Message  string          `json:"message"`
}

func progress(d details) *RebaseProgress {
	if d.Rebase == nil {
		return nil
	}
	return &d.Rebase.RebaseProgress
}

func snapshot(d details, reason string) Revision {
	return Revision{time.Now().UTC(), reason, slices.Clone(d.Changes), slices.Clone(d.Commits)}
}

// Rebase operates on the active checkout. The caller supplies chain snapshots,
// and only the contract can change accepted history after a successful review.
func (s *Service) Rebase(ctx context.Context, name string, q RebaseRequest) (RebaseResult, error) {
	var result RebaseResult
	dir, unlock, err := s.project(name)
	if err != nil {
		return result, err
	}
	defer unlock()
	d, err := readDetails(dir)
	if err != nil {
		return result, err
	}
	if err = requireActiveCheckout(d); err != nil {
		return result, err
	}
	if r := d.Rebase; r != nil {
		if r.Common < 1 || r.Common > len(r.Original.Changes) ||
			r.Published != len(r.Original.Changes)-r.Common ||
			r.Total != r.Published+len(r.Original.Commits) ||
			r.Step < 0 || r.Step > r.Total ||
			r.Ready && (r.Step != r.Total || len(d.Commits) < r.Published) {
			return result, errors.New("invalid saved rebase state; restore the checkout metadata from backup")
		}
	}
	if q.Action == "status" || q.Action == "log" {
		result.Progress = progress(d)
		result.Log = d.Reflog
		result.Message = "No rebase in progress"
		if d.Rebase != nil {
			result.Message = "Rebase in progress"
		}
		return result, nil
	}
	if d.Index != "" {
		return result, errors.New("commit or unstage changes before rebasing")
	}
	h, head, index, err := s.stagedTrees(ctx, dir, d)
	if err != nil {
		return result, err
	}
	work, err := s.workingTree(ctx, d.Path, head, index)
	if err != nil {
		return result, err
	}
	dirty := patch.Changed(head, work)
	r := d.Rebase
	for path := range q.Choices {
		if r == nil || q.Action != "continue" || !slices.Contains(r.Conflicts, path) {
			return result, fmt.Errorf("unexpected resolution for %q", path)
		}
	}
	var options replacementOptions
	if len(dirty) > 0 && r != nil && q.Action == "abort" {
		root := filepath.Join(dir, "recovery")
		if err = os.MkdirAll(root, 0700); err != nil {
			return result, err
		}
		options.abortBackup, err = os.MkdirTemp(root, "rebase-")
		if err != nil {
			return result, err
		}
	} else if len(dirty) > 0 && (r == nil || r.Ready || q.Action != "continue") {
		return result, errors.New("working files changed; save your edits separately and restore the checkout before proceeding, or continue with manual resolutions")
	}
	if r == nil {
		if q.Action != "start" && q.Action != "preview" && q.Action != "restore" {
			return result, errors.New("no rebase in progress")
		}
		for _, c := range d.Commits {
			if c.Submitted || c.CID != "" {
				return result, errors.New("update accepted commits or finish pending reviews first")
			}
		}
		if q.Action == "restore" {
			if q.Revision < 1 || q.Revision > len(d.Reflog) {
				return result, errors.New("unknown reflog entry")
			}
			saved := d.Reflog[q.Revision-1]
			d.Reflog = append(d.Reflog, snapshot(d, "before restore"))
			d.Changes, d.Commits = saved.Changes, saved.Commits
			result.Message = "Restored local revision"
		} else {
			result, err = s.planRebase(ctx, &d, q)
			if err != nil || d.Rebase == nil {
				return result, err
			}
			r = d.Rebase
		}
	} else {
		switch q.Action {
		case "abort":
			d.Changes, d.Commits, d.Rebase = r.Original.Changes, r.Original.Commits, nil
			result.Message = "Restored pre-rebase checkout"
			if options.abortBackup != "" {
				result.Message += " · displaced files saved in " + options.abortBackup
			}
		case "publish":
			if !r.Ready {
				return result, errors.New("resolve the rebase first")
			}
			result.Proposal, err = s.prepareRebase(ctx, dir, d, h)
			if err != nil {
				return result, err
			}
			r.Proposal = result.Proposal.CID
			result.Message = "Rebase prepared for review"
			result.Progress = progress(d)
			return result, writeDetails(dir, d)
		case "continue":
			if r.Ready {
				expected := slices.Clone(d.Changes)
				for _, c := range d.Commits[:r.Published] {
					expected = append(expected, c.CID)
				}
				if r.Proposal == "" || !hasPrefix(q.Accepted, expected) {
					return result, errors.New("waiting for the exact rebased history to be accepted")
				}
				d.Changes, d.Commits = expected, d.Commits[r.Published:]
				d.Reflog = append(d.Reflog, r.Original)
				d.Rebase = nil
				result.Message = "Accepted rebase synchronized"
			}
		case "skip":
			if r.Ready {
				return result, errors.New("no paused commit to skip")
			}
		default:
			return result, errors.New("rebase in progress; continue, skip or abort first")
		}
	}
	if d.Rebase != nil {
		if err = s.replayCommits(ctx, dir, &d, h, work, dirty, q); err != nil {
			return result, err
		}
		result.Message = "Rebase completed"
		if d.Rebase != nil {
			result.Message = "Resolve conflicts and continue"
			if r.Ready {
				result.Message = "Rebase ready for review"
			}
			result.Progress = progress(d)
		}
	}
	_, target, _, err := s.stagedTrees(ctx, dir, d)
	if err != nil {
		return result, err
	}
	return result, s.replaceCheckout(ctx, dir, d, h, work, target, options)
}

func hasPrefix(history, prefix []string) bool {
	return len(history) >= len(prefix) && slices.Equal(history[:len(prefix)], prefix)
}

func (s *Service) planRebase(ctx context.Context, d *details, q RebaseRequest) (RebaseResult, error) {
	var result RebaseResult
	if len(q.Base) == 0 || len(q.Accepted) == 0 || q.Onto == "" {
		return result, errors.New("missing accepted branch history")
	}
	if q.Onto == d.Name {
		if !slices.Equal(q.Accepted, q.Base) {
			return result, errors.New("use the current accepted history for this branch")
		}
	} else if !slices.Equal(q.Accepted, d.Changes) {
		return result, errors.New("update this branch before rebasing onto another branch")
	}
	common := 0
	for common < len(d.Changes) && common < len(q.Base) && d.Changes[common] == q.Base[common] {
		common++
	}
	if common == 0 {
		return result, errors.New("branches have no common history")
	}
	// A shared rebase may already have replaced this branch's accepted history.
	// Only unpublished work belongs on top of its new tip.
	if q.Onto == d.Name {
		common = len(d.Changes)
	}
	if slices.Equal(d.Changes, q.Base) || (q.Onto != d.Name && common == len(q.Base)) {
		result.Message = "Already up to date"
		return result, nil
	}
	n := len(d.Changes) - common
	if q.Action == "preview" {
		result.CanStart = true
		for _, cid := range d.Changes[common:] {
			info, err := s.PatchInfo(ctx, cid)
			if err != nil {
				return result, err
			}
			result.Preview = append(result.Preview, "Accepted · "+cmp.Or(info.Title, cid))
		}
		for _, c := range d.Commits {
			result.Preview = append(result.Preview, "Local · "+c.Message)
		}
		result.Message = fmt.Sprintf("Replay %d commits onto %s", len(result.Preview), q.Onto)
		if q.Onto != d.Name {
			result.Message += " (requires review)"
		}
		return result, nil
	}
	r := &rebaseState{
		Original:       snapshot(*d, "before rebase onto "+q.Onto),
		Common:         common,
		Published:      n,
		RebaseProgress: RebaseProgress{Onto: q.Onto, Total: n + len(d.Commits)},
	}
	d.Changes, d.Commits, d.Rebase = slices.Clone(q.Base), nil, r
	return result, nil
}
