package localapi

import (
	"errors"
	"io/fs"
	"net/http"

	"github.com/ipelmar/bonafile/internal/project"
)

func registerStaging(post registerPOST, service *project.Service) {
	post("checkout_branch", func(r *http.Request, in input) (response, error) {
		path, err := service.CheckoutBranch(r.Context(), in.CurrentName, in.Name, in.Changes)
		return response{"path": path, "branch": in.Name}, err
	})
	post("create_merge_patch", func(r *http.Request, in input) (response, error) {
		info := project.PatchInfo{Title: in.CommitMessage, Description: in.Description, SourceHash: in.SourceHash,
			TargetHash: in.TargetHash, SourceBranch: in.SourceBranch}
		cid, err := service.CreateMergePatch(r.Context(), in.Changes, in.SourceChanges, in.MergeBase, info)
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
