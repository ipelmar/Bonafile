package localapi

import (
	"context"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/src/project"
)

const projectReadTimeout = 5 * time.Minute

func registerBrowse(mux *http.ServeMux, post registerPOST, service *project.Service) {
	mux.HandleFunc("GET /api/file_preview", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		name := query.Get("file_name")
		ctx, cancel := context.WithTimeout(r.Context(), projectReadTimeout)
		defer cancel()
		content, err := service.FileBytes(ctx, name, query["change"])
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, fs.ErrNotExist) {
				status = http.StatusNotFound
			}
			writeJSON(w, status, response{"error": err.Error()})
			return
		}
		extension := path.Ext(strings.ReplaceAll(name, "\\", "/"))
		contentType := mime.TypeByExtension(extension)
		if contentType == "" || contentType == "application/octet-stream" {
			contentType = http.DetectContentType(content)
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", "inline")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(content)
	})
	post("get_patch_info", func(r *http.Request, in input) (response, error) {
		info, err := service.PatchInfo(r.Context(), in.Patch)
		return response{"info": info}, err
	})
	post("get_project_files", func(r *http.Request, in input) (response, error) {
		files, err := service.Files(r.Context(), in.Changes)
		for i, name := range files.Files {
			files.Files[i] = strings.ReplaceAll(name, "/", "\\")
		}
		for i, name := range files.Directories {
			files.Directories[i] = strings.ReplaceAll(name, "/", "\\")
		}
		return response{"files": files.Files, "directories": files.Directories}, err
	})
	post("get_file", func(r *http.Request, in input) (response, error) {
		content, text, err := service.File(r.Context(), in.FileName, in.Changes)
		if text {
			return response{"file": content}, err
		}
		return response{"cid": content}, err
	})
}
