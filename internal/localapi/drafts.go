package localapi

import (
	"errors"
	"io/fs"
	"net/http"

	"github.com/ipelmar/bonafile/internal/project"
)

func registerDrafts(post registerPOST, service *project.Service) {
	post("get_my_changes", func(r *http.Request, in input) (response, error) {
		names, dirty, err := service.MyChanges(r.Context(), in.Name, in.Patches)
		if errors.Is(err, fs.ErrNotExist) && names == nil {
			status, checkErr := service.Check(in.Name, in.Patches)
			if checkErr == nil && status == project.Untracked {
				return message(project.Untracked, nil)
			}
		}
		return response{"my_changes": names, "unSavedChanges": dirty}, err
	})
	post("save_changes", func(r *http.Request, in input) (response, error) {
		return message(service.Save(r.Context(), in.Name, in.Changes))
	})
	post("upload_changes", func(r *http.Request, in input) (response, error) {
		cid, err := service.Upload(r.Context(), in.Name, in.ChangeName, in.KeepVisible)
		return response{"ipfsCID": cid}, err
	})
	post("confirm_upload", func(_ *http.Request, in input) (response, error) {
		return message("success", service.ConfirmUpload(in.Name, in.ChangeName))
	})
	post("delete_change", func(_ *http.Request, in input) (response, error) {
		return message("success", service.DeleteDraft(in.Name, in.ChangeName))
	})
}
