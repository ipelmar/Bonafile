package localapi

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/src/project"
	"github.com/ipelmar/bonafile/src/storage"
)

func registerProjects(mux *http.ServeMux, post registerPOST, service *project.Service, timeout time.Duration, seedProject SetProjectSeeding) {
	mux.HandleFunc("POST /api/download_project_archive", func(w http.ResponseWriter, r *http.Request) {
		in, ok := decodeInput(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		archive, err := service.Archive(ctx, in.Changes)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, response{"error": err.Error()})
			return
		}
		name := strings.Map(func(char rune) rune {
			if char == '/' || char == '\\' || char < 0x20 {
				return '_'
			}
			return char
		}, strings.TrimSpace(in.FileName))
		if name == "" || name == "." || name == ".." {
			name = "bonafile-project"
		}
		contentDisposition := mime.FormatMediaType("attachment", map[string]string{"filename": name + ".zip"})
		if contentDisposition == "" {
			contentDisposition = `attachment; filename="bonafile-project.zip"`
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", contentDisposition)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(len(archive)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(archive)
	})
	mux.HandleFunc("GET /api/getLocalProjects", handler(func(_ *http.Request, _ input) (response, error) {
		list, err := service.Projects()
		return response{"projects": list}, err
	}, timeout, nil))
	post("unlock_project", func(r *http.Request, in input) (response, error) {
		key, label, err := service.UnlockPrivate(r.Context(), in.Name, in.Password)
		return response{"key": key, "label": label}, err
	})
	post("private_label", func(r *http.Request, in input) (response, error) {
		label, err := service.ReadPrivateLabel(r.Context(), in.Name)
		return response{"label": label}, err
	})
	post("create_private_label", func(r *http.Request, in input) (response, error) {
		name, err := service.PrivateLabel(storage.WithPrivateLabelBackend(r.Context(), in.CurrentName), in.Name, in.Repository)
		return response{"name": name}, err
	})
	post("upload", func(r *http.Request, in input) (response, error) {
		ctx, err := storage.WithBackend(r.Context(), in.StorageBackend)
		if err != nil {
			return nil, err
		}
		if in.Private {
			name, cid, err := service.CreatePrivate(ctx, in.Name, in.Path, in.Password)
			return response{"name": name, "ipfsCID": cid}, err
		}
		cid, err := service.Create(ctx, in.Name, in.Path)
		return response{"ipfsCID": cid}, err
	})
	for route, enabled := range map[string]bool{"seed_project": true, "unseed_project": false} {
		post(route, func(r *http.Request, in input) (response, error) {
			if seedProject == nil {
				return nil, errors.New("project seeding is unavailable on this server")
			}
			return message("success", seedProject(r.Context(), in.Name, enabled))
		})
	}
	post("fetch_missing_history", func(r *http.Request, in input) (response, error) {
		results, err := service.FetchMissingHistory(r.Context(), in.Changes)
		return response{"objects": results}, err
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
