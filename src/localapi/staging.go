package localapi

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/ipelmar/bonafile/src/project"
)

func registerStaging(post registerPOST, service *project.Service) {
	post("rebase", func(r *http.Request, in input) (response, error) {
		result, err := service.Rebase(r.Context(), in.Name, project.RebaseRequest{Action: in.RebaseAction, Onto: in.SourceBranch, Accepted: in.Changes, Base: in.SourceChanges, Choices: in.Choices, Revision: in.Revision})
		return response{"result": result}, err
	})
	post("worktree_diff", func(r *http.Request, in input) (response, error) {
		diffs, err := service.Diff(r.Context(), in.Name, in.Staged)
		if err != nil {
			return nil, err
		}
		if len(in.Paths) > 0 {
			selected := diffs[:0]
			for _, diff := range diffs {
				for _, requested := range in.Paths {
					requested = filepath.ToSlash(filepath.Clean(requested))
					if requested == diff.Path || strings.HasPrefix(diff.Path, strings.TrimSuffix(requested, "/")+"/") {
						selected = append(selected, diff)
						break
					}
				}
			}
			diffs = selected
		}
		return formattedDiffs(diffs)
	})
	post("history_diff", func(r *http.Request, in input) (response, error) {
		diffs, err := service.HistoryDiff(r.Context(), in.Changes, in.Index)
		if err != nil {
			return nil, err
		}
		return formattedDiffs(diffs)
	})
	post("history_blame", func(r *http.Request, in input) (response, error) {
		lines, err := service.HistoryBlame(r.Context(), in.Changes, in.FileName)
		return response{"lines": lines}, err
	})
	post("checkout_branch", func(r *http.Request, in input) (response, error) {
		path, err := service.CheckoutBranch(r.Context(), in.CurrentName, in.Name, in.Changes)
		return response{"path": path, "branch": in.Name}, err
	})
	post("create_merge_patch", func(r *http.Request, in input) (response, error) {
		info := project.PatchInfo{Title: in.CommitMessage, Description: in.Description, SourceHash: in.SourceHash,
			TargetHash: in.TargetHash, SourceBranch: in.SourceBranch}
		cid, err := service.ResolveMerge(r.Context(), in.Changes, in.SourceChanges, in.MergeBase, info, in.Choices, in.Edits)
		var conflicts *project.MergeConflicts
		if in.InspectConflicts && errors.As(err, &conflicts) {
			return response{"conflict_paths": conflicts.Paths, "editable_paths": conflicts.Editable}, nil
		}
		return response{"ipfsCID": cid}, err
	})
	post("worktree_status", func(r *http.Request, in input) (response, error) {
		status, err := service.WorkStatus(r.Context(), in.Name)
		if errors.Is(err, fs.ErrNotExist) {
			state, checkErr := service.Check(in.Name, nil)
			if checkErr == nil && state == project.Untracked {
				return response{"tracked": false}, nil
			}
		}
		return response{"tracked": true, "status": status}, err
	})
	post("restore_worktree", func(r *http.Request, in input) (response, error) {
		backup, err := service.RestoreWithBackup(r.Context(), in.Name, in.Paths, in.All, false)
		return response{"backup": backup}, err
	})
	post("stage_changes", func(r *http.Request, in input) (response, error) {
		return message("success", service.Stage(r.Context(), in.Name, in.Paths, in.All, in.Unstage))
	})
	post("commit_changes", func(r *http.Request, in input) (response, error) {
		commit, err := service.Commit(r.Context(), in.Name, in.CommitMessage, in.Description, in.Amend)
		return response{"commit": commit}, err
	})
	post("publish_commit", func(r *http.Request, in input) (response, error) {
		cid, err := service.PublishCommit(r.Context(), in.Name, in.CommitID, in.Changes)
		return response{"ipfsCID": cid}, err
	})
	post("confirm_commit", func(_ *http.Request, in input) (response, error) {
		return message("success", service.ConfirmCommit(in.Name, in.CommitID, in.Patch))
	})
	post("reset_local", func(_ *http.Request, in input) (response, error) {
		return message("success", service.ResetLocal(in.Name))
	})
}

func formattedDiffs(diffs []project.FileDiff) (response, error) {
	files := make([]map[string]string, 0, len(diffs))
	for _, diff := range diffs {
		var rendered bytes.Buffer
		if err := project.FormatDiff(&rendered, diff); err != nil {
			return nil, err
		}
		files = append(files, map[string]string{"path": diff.Path, "diff": rendered.String()})
	}
	return response{"files": files}, nil
}
