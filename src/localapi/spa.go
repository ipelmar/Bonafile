package localapi

import (
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

func spa(web fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if web == nil {
			http.Error(w, "build the React app and pass its build directory to -web", http.StatusNotFound)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" && fs.ValidPath(name) {
			if info, err := fs.Stat(web, name); err == nil && info.Mode().IsRegular() {
				http.ServeFileFS(w, r, web, name)
				return
			}
		}
		index, err := fs.ReadFile(web, "index.html")
		if err != nil {
			http.Error(w, fmt.Sprintf("React build unavailable: %v", err), http.StatusNotFound)
			return
		}
		// IPFS builds use a relative base for gateway paths. Always normalize it
		// in the local server response, including builds that already contain a
		// relative <base href="./">. Otherwise a refresh at /project/name loads
		// the app assets from /project/assets and receives this HTML fallback.
		indexHTML := string(index)
		lowerIndex := strings.ToLower(indexHTML)
		if baseStart := strings.Index(lowerIndex, "<base"); baseStart >= 0 {
			if tagEnd := strings.Index(indexHTML[baseStart:], ">"); tagEnd >= 0 {
				indexHTML = indexHTML[:baseStart] + `<base href="/">` + indexHTML[baseStart+tagEnd+1:]
			}
		} else if headStart := strings.Index(lowerIndex, "<head"); headStart >= 0 {
			if tagEnd := strings.Index(indexHTML[headStart:], ">"); tagEnd >= 0 {
				insertAt := headStart + tagEnd + 1
				indexHTML = indexHTML[:insertAt] + `<base href="/">` + indexHTML[insertAt:]
			}
		}
		index = []byte(indexHTML)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method != http.MethodHead {
			_, _ = w.Write(index)
		}
	})
}
