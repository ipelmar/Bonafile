package localapi

import (
	"net/http"
	"strings"

	"github.com/ipelmar/bonafile/internal/project"
)

func registerBrowse(post registerPOST, service *project.Service) {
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
