package localapi

import (
	"net/http"
	"time"

	"github.com/ipelmar/bonafile/internal/project"
)

func registerProjects(mux *http.ServeMux, post registerPOST, service *project.Service, timeout time.Duration) {
	mux.HandleFunc("GET /api/getLocalProjects", handler(func(_ *http.Request, _ input) (response, error) {
		list, err := service.Projects()
		return response{"projects": list}, err
	}, timeout, nil))
	post("upload", func(r *http.Request, in input) (response, error) {
		cid, err := service.Create(r.Context(), in.Name, in.Path)
		return response{"ipfsCID": cid}, err
	})
	post("download_project", func(r *http.Request, in input) (response, error) {
		return message(service.Download(r.Context(), in.FileName, in.Path, in.Changes))
	})
	post("check-project", func(_ *http.Request, in input) (response, error) {
		return message(service.Check(in.Name, in.Changes))
	})
	post("accept_change", func(r *http.Request, in input) (response, error) {
		return message("success", service.Accept(r.Context(), in.Name, in.Patch, false))
	})
	post("accept_remove", func(r *http.Request, in input) (response, error) {
		return message("success", service.Accept(r.Context(), in.Name, in.Patch, true))
	})
	post("search_conflicts", func(r *http.Request, in input) (response, error) {
		status, conflicts, err := service.Conflicts(r.Context(), in.Name, in.Changes)
		return response{"message": status, "conflicts": conflicts}, err
	})
	post("update_project", func(r *http.Request, in input) (response, error) {
		return message(project.Updated, service.Update(r.Context(), in.Name, in.Changes, in.Conflicts))
	})

}
