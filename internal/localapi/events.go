package localapi

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/gorilla/websocket"
	"github.com/ipelmar/bonafile/internal/project"
)

type liveEvent struct {
	Type     string `json:"type"`
	Name     string `json:"name,omitempty"`
	Resource string `json:"resource,omitempty"`
	At       int64  `json:"at"`
}

type eventClient struct {
	connection *websocket.Conn
	writeMu    sync.Mutex
}

type eventHub struct {
	mu      sync.Mutex
	clients map[*eventClient]struct{}
	upgrade websocket.Upgrader
	origins map[string]struct{}
}

func newEventHub(origins map[string]struct{}) *eventHub {
	return &eventHub{
		clients: make(map[*eventClient]struct{}),
		origins: origins,
		upgrade: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				source := r.Header.Get("Origin")
				origin, ok := normalizeOrigin(source)
				if !ok {
					return false
				}
				parsed, err := url.Parse(source)
				if err == nil && parsed.Scheme == "http" && loopback(parsed.Host) {
					return true
				}
				_, allowed := origins[origin]
				return allowed
			},
		},
	}
}

func (h *eventHub) serveHTTP(w http.ResponseWriter, r *http.Request) {
	connection, err := h.upgrade.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	client := &eventClient{connection: connection}
	h.mu.Lock()
	h.clients[client] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, client)
		h.mu.Unlock()
		_ = connection.Close()
	}()
	for {
		if _, _, err := connection.ReadMessage(); err != nil {
			return
		}
	}
}

func (h *eventHub) publish(resource, name string) {
	event, err := json.Marshal(liveEvent{Type: "changed", Resource: resource, Name: name, At: time.Now().UnixMilli()})
	if err != nil {
		return
	}
	h.mu.Lock()
	clients := make([]*eventClient, 0, len(h.clients))
	for client := range h.clients {
		clients = append(clients, client)
	}
	h.mu.Unlock()
	for _, client := range clients {
		client.writeMu.Lock()
		_ = client.connection.SetWriteDeadline(time.Now().Add(2 * time.Second))
		writeErr := client.connection.WriteMessage(websocket.TextMessage, event)
		client.writeMu.Unlock()
		if writeErr != nil {
			h.mu.Lock()
			delete(h.clients, client)
			h.mu.Unlock()
			_ = client.connection.Close()
		}
	}
}

func watchWorkspaces(service *project.Service, hub *eventHub) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return
	}
	go func() {
		defer watcher.Close()
		watched := make(map[string][]string)
		ignoredDirectory := func(name string) bool {
			switch name {
			case ".patches", ".git", "node_modules", "vendor":
				return true
			default:
				return false
			}
		}
		addTree := func(root string) {
			_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil || !entry.IsDir() {
					return nil
				}
				base := entry.Name()
				if path != root && ignoredDirectory(base) {
					return filepath.SkipDir
				}
				_ = watcher.Add(path)
				return nil
			})
		}
		update := func() {
			workspaces, err := service.WorkspacePaths()
			if err != nil {
				return
			}
			next := make(map[string][]string)
			for _, workspace := range workspaces {
				path, err := filepath.Abs(workspace.Path)
				if err != nil {
					continue
				}
				next[path] = append(next[path], workspace.Name)
			}
			for path := range next {
				if _, exists := watched[path]; !exists {
					addTree(path)
				}
			}
			watched = next
		}
		update()
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		var debounce *time.Timer
		var debounceC <-chan time.Time
		var changedPaths = make(map[string]struct{})
		flush := func() {
			for file := range changedPaths {
				for root, names := range watched {
					relative, err := filepath.Rel(root, file)
					if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
						continue
					}
					for _, name := range names {
						hub.publish("workspace", name)
					}
				}
			}
			clear(changedPaths)
		}
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) == 0 {
					continue
				}
				if event.Op&fsnotify.Create != 0 {
					if info, statErr := os.Stat(event.Name); statErr == nil && info.IsDir() {
						if !ignoredDirectory(filepath.Base(event.Name)) {
							addTree(event.Name)
						}
					}
				}
				changedPaths[event.Name] = struct{}{}
				if debounce == nil {
					debounce = time.NewTimer(120 * time.Millisecond)
				} else {
					if !debounce.Stop() {
						select {
						case <-debounce.C:
						default:
						}
					}
					debounce.Reset(120 * time.Millisecond)
				}
				debounceC = debounce.C
			case <-debounceC:
				flush()
				debounce = nil
				debounceC = nil
			case <-ticker.C:
				update()
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				_ = err
			}
		}
	}()
}
