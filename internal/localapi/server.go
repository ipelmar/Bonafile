// Package localapi implements the browser-facing Decommit API.
package localapi

import (
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/internal/project"
)

type registerPOST func(string, action)

func New(service *project.Service, web fs.FS, timeout time.Duration) http.Handler {
	mux := http.NewServeMux()
	hub := newEventHub()
	post := func(path string, do action) {
		mutations := map[string]bool{
			"upload": true, "download_project": true, "accept_change": true, "accept_remove": true,
			"update_project": true, "save_changes": true, "upload_changes": true, "confirm_upload": true,
			"delete_change": true, "checkout_branch": true, "stage_changes": true, "commit_changes": true,
			"publish_commit": true, "confirm_commit": true, "reset_local": true,
		}
		var publish func(input)
		if mutations[path] {
			publish = func(in input) {
				name := in.Name
				if name == "" {
					name = in.CurrentName
				}
				if name == "" {
					name = in.FileName
				}
				hub.publish(path, name)
			}
		}
		mux.HandleFunc("POST /api/"+path, handler(do, timeout, publish))
	}
	mux.HandleFunc("GET /api/events", hub.serveHTTP)
	registerProjects(mux, post, service, timeout)
	registerBrowse(post, service)
	registerDrafts(post, service)
	registerStaging(post, service)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, response{"error": "unknown API route or method"})
	})
	mux.Handle("/", spa(web))
	if web != nil {
		watchWorkspaces(service, hub)
	}
	return localOnly(mux)
}

func loopback(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopback(r.Host) {
			http.Error(w, "use a loopback address", http.StatusForbidden)
			return
		}
		if source := r.Header.Get("Origin"); source != "" {
			origin, err := url.Parse(source)
			if err != nil || !loopback(origin.Host) || origin.Scheme != "http" {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}
