package localapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ipelmar/bonafile/src/ipfs"
	"github.com/ipelmar/bonafile/src/services"
)

func TestCloneCanSeedFromServices(t *testing.T) {
	ctx := t.Context()
	svc, source, base := fixture(t)
	t.Chdir(source)
	must(t, os.WriteFile(filepath.Join("src", "x.txt"), []byte("accepted update\n"), 0600))
	must(t, svc.Stage(ctx, "demo", nil, true, false))
	commit, err := svc.Commit(ctx, "demo", "Update file", "", false)
	must(t, err)
	head, err := svc.PublishCommit(ctx, "demo", commit.ID, []string{base})
	must(t, err)
	parent := filepath.Dir(source)
	const clone = "demo@release"
	_, err = svc.Download(ctx, clone, parent, []string{base, head})
	must(t, err)
	assertText(t, filepath.Join(parent, clone, "src", "x.txt"), "accepted update\n")

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	kuboDir := t.TempDir()
	t.Setenv("BONAFILE_KUBO_DIR", kuboDir)
	must(t, os.WriteFile(filepath.Join(kuboDir, "ipfs"), []byte(`#!/bin/sh
case "$1" in
  version) echo 0.43.0 ;;
  config) echo pinned ;;
  *) exit 1 ;;
esac
`), 0700))
	pins := make(map[string]struct{})
	storage, err := ipfs.NewKubo("http://127.0.0.1:5001", &http.Client{Transport: handlerTransport{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v0/version":
			w.WriteHeader(http.StatusOK)
		case "/api/v0/pin/ls":
			must(t, json.NewEncoder(w).Encode(map[string]any{"Keys": pins}))
		case "/api/v0/pin/add":
			cid := strings.TrimPrefix(r.URL.Query().Get("arg"), "/ipfs/")
			pins[cid] = struct{}{}
		default:
			t.Errorf("unexpected Kubo request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})}})
	must(t, err)

	// The last configured deployment has no projects. The clone's history is local.
	manifest := filepath.Join(parent, "deployment.json")
	must(t, os.WriteFile(manifest, []byte(`{"address":"0x0000000000000000000000000000000000000001","chainId":31337}`), 0600))
	defaultClient := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = defaultClient })
	http.DefaultClient = &http.Client{Transport: handlerTransport{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Method string }
		must(t, json.NewDecoder(r.Body).Decode(&request))
		result := "0x7a69"
		if request.Method == "eth_call" {
			result = fmt.Sprintf("0x%064x%064x", 32, 0)
		}
		must(t, json.NewEncoder(w).Encode(map[string]string{"result": result}))
	})}}
	controller, err := services.New(services.Options{ChainManifest: manifest}, storage, svc)
	must(t, err)
	status := func() services.Status {
		t.Helper()
		for _, row := range controller.Status(ctx) {
			if row.Label == clone {
				return row
			}
		}
		t.Fatalf("Services did not list the clone %q", clone)
		return services.Status{}
	}
	if row := status(); row.Running || !strings.Contains(row.Details, "not selected") || len(pins) != 0 {
		t.Fatalf("new clone should be listed for opt-in seeding: %+v, pins %v", row, pins)
	}
	pins[base] = struct{}{}
	row := status()
	if row.Running || !strings.Contains(row.Details, "1/2") {
		t.Fatalf("a partly pinned clone should offer to seed: %+v", row)
	}
	_, err = controller.Toggle(ctx, row.Name, !row.Running)
	must(t, err)
	selected, err := controller.SelectedProjects()
	must(t, err)
	if row := status(); !row.Running || !strings.Contains(row.Details, "2/2") || !slices.Equal(selected, []string{clone}) {
		t.Fatalf("clone should be fully seeded: %+v, selection %v", row, selected)
	}
}
