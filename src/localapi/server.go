// Package localapi implements the browser-facing Bonafile API.
package localapi

import (
	"context"
	"errors"
	"github.com/ipelmar/bonafile/src/config"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/src/project"
	"github.com/ipelmar/bonafile/src/services"
)

type registerPOST func(string, action)
type SeedProject func(context.Context, string) error
type SetProjectSeeding func(context.Context, string, bool) error
type GetLocalNodeInfo func(context.Context) (LocalNodeInfo, error)

type InspectIPFS func(context.Context, []string, bool) (services.Availability, error)

type LocalNodeInfo struct {
	NodeID         string   `json:"nodeId"`
	IPFSOnline     bool     `json:"ipfsOnline"`
	SeededProjects []string `json:"seededProjects"`
}

func New(service *project.Service, web fs.FS, timeout time.Duration, configuredOrigins ...string) http.Handler {
	return NewWithSeeding(service, web, timeout, nil, configuredOrigins...)
}

func NewWithSeeding(service *project.Service, web fs.FS, timeout time.Duration, seedProject SeedProject, configuredOrigins ...string) http.Handler {
	return NewWithLocalNodeInfo(service, web, timeout, seedProject, nil, configuredOrigins...)
}

func NewWithLocalNodeInfo(service *project.Service, web fs.FS, timeout time.Duration, seedProject SeedProject, getLocalNodeInfo GetLocalNodeInfo, configuredOrigins ...string) http.Handler {
	return NewWithNodeServices(service, web, timeout, seedProject, getLocalNodeInfo, nil, configuredOrigins...)
}

func NewWithNodeServices(service *project.Service, web fs.FS, timeout time.Duration, seedProject SeedProject, getLocalNodeInfo GetLocalNodeInfo, inspect InspectIPFS, configuredOrigins ...string) http.Handler {
	var toggle SetProjectSeeding
	if seedProject != nil {
		toggle = func(ctx context.Context, name string, enabled bool) error {
			if !enabled {
				return errors.New("unseeding is unavailable on this server")
			}
			return seedProject(ctx, name)
		}
	}
	return NewWithProjectSeeding(service, web, timeout, toggle, getLocalNodeInfo, inspect, configuredOrigins...)
}
func NewWithProjectSeeding(service *project.Service, web fs.FS, timeout time.Duration, seedProject SetProjectSeeding, getLocalNodeInfo GetLocalNodeInfo, inspect InspectIPFS, configuredOrigins ...string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+config.LocalHealthPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(config.LocalPIDHeader, strconv.Itoa(os.Getpid()))
		w.WriteHeader(http.StatusNoContent)
	})
	allowedOrigins := make(map[string]struct{}, len(configuredOrigins))
	for _, configured := range configuredOrigins {
		if origin, ok := normalizeOrigin(configured); ok {
			allowedOrigins[origin] = struct{}{}
		}
	}
	hub := newEventHub(allowedOrigins)
	post := func(path string, do action) {
		mutations := map[string]bool{
			"rebase": true, "upload": true, "download_project": true, "accept_change": true, "accept_remove": true,
			"update_project": true, "save_changes": true, "upload_changes": true, "confirm_upload": true,
			"delete_change": true, "checkout_branch": true, "stage_changes": true, "commit_changes": true,
			"publish_commit": true, "confirm_commit": true, "reset_local": true, "seed_project": true, "unseed_project": true, "restore_worktree": true,
		}
		var publish func(input)
		if mutations[path] {
			publish = func(in input) {
				if path == "rebase" && (in.RebaseAction == "status" || in.RebaseAction == "preview" || in.RebaseAction == "log") {
					return
				}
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
	if inspect != nil {
		post("ipfs_availability", func(r *http.Request, in input) (response, error) {
			result, err := inspect(r.Context(), in.Changes, in.Providers)
			return response{"availability": result}, err
		})
	}
	mux.HandleFunc("GET /api/events", hub.serveHTTP)
	mux.HandleFunc("GET /api/getLocalNodeInfo", func(w http.ResponseWriter, r *http.Request) {
		if getLocalNodeInfo == nil {
			writeJSON(w, http.StatusOK, response{"nodeId": "", "ipfsOnline": false, "seededProjects": []string{}})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		info, err := getLocalNodeInfo(ctx)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, response{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, response{"nodeId": info.NodeID, "ipfsOnline": info.IPFSOnline, "seededProjects": info.SeededProjects})
	})
	registerProjects(mux, post, service, timeout, seedProject)
	registerBrowse(mux, post, service)
	post("local_settings", func(r *http.Request, in input) (response, error) {
		if in.RecoverInterruptedUpdates != nil {
			if err := service.SaveSettings(project.LocalSettings{RecoverInterruptedUpdates: *in.RecoverInterruptedUpdates}); err != nil {
				return nil, err
			}
		}
		settings, err := service.Settings()
		return response{"settings": settings}, err
	})
	registerDrafts(post, service)
	registerStaging(post, service)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, response{"error": "unknown API route or method"})
	})
	mux.Handle("/", spa(web))
	if web != nil {
		watchWorkspaces(service, hub)
	}
	return localOnly(mux, allowedOrigins)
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

func localOnly(next http.Handler, configured map[string]struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopback(r.Host) {
			http.Error(w, "use a loopback address", http.StatusForbidden)
			return
		}
		if source := r.Header.Get("Origin"); source != "" {
			origin, ok := normalizeOrigin(source)
			_, explicitlyAllowed := configured[origin]
			parsed, parseErr := url.Parse(source)
			isLoopbackOrigin := parseErr == nil && parsed.Scheme == "http" && loopback(parsed.Host)
			if !ok || (!isLoopbackOrigin && !explicitlyAllowed) {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", source)
			w.Header().Add("Vary", "Origin")
			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Bonafile-Project-Key")
				if strings.EqualFold(r.Header.Get("Access-Control-Request-Private-Network"), "true") {
					w.Header().Set("Access-Control-Allow-Private-Network", "true")
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			if encoded := r.Header.Get("X-Bonafile-Project-Key"); encoded != "" {
				ctx, err := project.WithPrivateKey(r.Context(), encoded)
				if err != nil {
					writeJSON(w, http.StatusBadRequest, response{"error": err.Error()})
					return
				}
				r = r.WithContext(ctx)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func normalizeOrigin(value string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
		parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	return strings.ToLower(parsed.Scheme + "://" + parsed.Host), true
}
