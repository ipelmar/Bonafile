package project

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/ipelmar/bonafile/src/patch"
)

// Advance the original and rebased trees independently. On conflict the
// checkout holds the new tip and Step still points at the unconsumed patch.
func (s *Service) replayCommits(ctx context.Context, dir string, d *details, h *patch.History, work patch.Tree, dirty []string, q RebaseRequest) error {
	r := d.Rebase
	original := r.Original
	refs := slices.Clone(original.Changes)
	for _, commit := range original.Commits {
		refs = append(refs, "local:"+commit.ID)
	}
	base, err := h.Load(ctx, refs[:r.Common+r.Step])
	if err != nil {
		return err
	}
	_, tip, _, err := s.stagedTrees(ctx, dir, *d)
	if err != nil {
		return err
	}
	for r.Step < r.Total {
		ref := refs[r.Common+r.Step]
		after, err := h.Replay(ctx, base, []string{ref})
		if err != nil {
			return err
		}
		info := PatchInfo{}
		published := r.Step < r.Published
		if published {
			info, err = s.PatchInfo(ctx, ref)
			if err != nil {
				return err
			}
			if info.Title == "" {
				info.Title = ref
			}
		} else {
			c := original.Commits[r.Step-r.Published]
			info.Title, info.Description = c.Message, c.Description
		}
		conflicts := collisions(base, after, tip)
		r.Title = info.Title
		r.Conflicts = slices.Sorted(maps.Keys(conflicts))
		if len(conflicts) > 0 && q.Action == "start" {
			return nil
		}
		for _, path := range dirty {
			if !slices.ContainsFunc(r.Conflicts, func(parent string) bool { return patch.Within(path, parent) && q.Choices[parent] == "manual" }) {
				return fmt.Errorf("unexpected edit %q; mark edited conflicts manual and save unrelated changes separately", path)
			}
		}
		merged := patch.Tree{Folders: maps.Clone(tip.Folders), Files: maps.Clone(tip.Files)}
		if q.Action != "skip" {
			for _, path := range patch.Changed(base, after) {
				if _, covered := coveringConflict(conflicts, path); covered {
					continue
				}
				if _, conflict := conflicts[path]; !conflict {
					applyPath(merged, after, path)
				}
			}
			for _, path := range r.Conflicts {
				source := after
				switch q.Choices[path] {
				case "ours":
					continue
				case "theirs":
				case "manual":
					source = work
				default:
					return fmt.Errorf("choose ours, theirs or manual for %q", path)
				}
				removePath(merged, path, true)
				for p := range source.Files {
					if patch.Within(p, path) {
						applyPath(merged, source, p)
					}
				}
				for p := range source.Folders {
					if patch.Within(p, path) {
						applyPath(merged, source, p)
					}
				}
			}
		}
		// Keep one slot per accepted author, even for a skipped or redundant patch.
		if published || !patch.Equal(merged, tip) {
			c, err := writeReplay(ctx, dir, d.Path, h, tip, merged, info, q.Choices)
			if err != nil {
				return err
			}
			d.Commits = append(d.Commits, c)
			tip, err = h.Replay(ctx, tip, []string{"local:" + c.ID})
			if err != nil {
				return err
			}
		}
		base = after
		r.Step++
		r.Title = ""
		r.Conflicts = nil
		dirty = nil
		q = RebaseRequest{Action: "start"}
	}
	if r.Onto != d.Name {
		r.Ready = true
	} else {
		d.Reflog = append(d.Reflog, original)
		d.Rebase = nil
	}
	return nil
}
