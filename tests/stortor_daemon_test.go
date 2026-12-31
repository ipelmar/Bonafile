package tests

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/ipelmar/bonafile/src/ipfs"
	"github.com/ipelmar/bonafile/src/project"
	"github.com/ipelmar/bonafile/src/storage"
)

func TestStorTorDaemonWorkflow(t *testing.T) {
	binary := os.Getenv("STORTOR_BIN")
	if binary == "" {
		t.Skip("set STORTOR_BIN to a StorTor binary with the directory API")
	}
	root, err := os.MkdirTemp("", "bonafile-stortor-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	repository := filepath.Join(root, "repository")
	command := exec.CommandContext(ctx, binary, "-data", repository, "-socket", filepath.Join(root, "bettor.sock"), "daemon")
	var daemonLogs bytes.Buffer
	command.Stderr = &daemonLogs
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		if err := command.Wait(); err != nil && t.Failed() {
			t.Log(daemonLogs.String())
		}
	}()
	client, err := storage.New(filepath.Join(repository, "control", "stortor.sock"))
	if err != nil {
		t.Fatal(err)
	}
	for {
		probe, cancelProbe := context.WithTimeout(ctx, time.Second)
		err := client.Ready(probe)
		cancelProbe()
		if err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("StorTor did not start: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
	}

	payload := bytes.Repeat([]byte("a local chunked file\n"), 20_000)
	fileCID, err := client.Add(ctx, "sample.bin", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	var fetched bytes.Buffer
	if err := client.Cat(ctx, fileCID, &fetched); err != nil || !bytes.Equal(fetched.Bytes(), payload) {
		t.Fatalf("file round trip: %v, got %d bytes", err, fetched.Len())
	}
	pinned, err := client.IsPinned(ctx, fileCID)
	if err != nil || !pinned {
		t.Fatalf("new file pin = %t, %v", pinned, err)
	}
	if err := client.Unpin(ctx, fileCID); err != nil {
		t.Fatal(err)
	}
	pinned, err = client.IsPinned(ctx, fileCID)
	if err != nil || pinned {
		t.Fatalf("removed file pin = %t, %v", pinned, err)
	}

	source := filepath.Join(root, "project")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "nested", "source.txt"), []byte("project source"), 0600); err != nil {
		t.Fatal(err)
	}
	service, err := project.New(filepath.Join(root, "registry"), client)
	if err != nil {
		t.Fatal(err)
	}
	projectCID, err := service.Create(ctx, "directory-project", source)
	if err != nil {
		t.Fatal(err)
	}
	if local, err := client.HasLocalRoot(ctx, projectCID); err != nil || !local {
		t.Fatalf("project manifest exists = %t, %v", local, err)
	}
	if links, err := client.Links(ctx, projectCID, "."); err != nil || len(links) == 0 {
		t.Fatalf("project manifest links = %v, %v", links, err)
	}

	privateSource := filepath.Join(root, "private-project")
	if err := os.Mkdir(privateSource, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(privateSource, "secret.txt"), []byte("private source"), 0600); err != nil {
		t.Fatal(err)
	}
	name, _, err := service.CreatePrivate(ctx, "private", privateSource, "a test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if !project.IsPrivate(name) {
		t.Fatalf("private project CID was unrecognized: %q", name)
	}
	if _, label, err := service.UnlockPrivate(ctx, name, "a test passphrase"); err != nil || label != "private" {
		t.Fatalf("unlock private CID: %q, %v", label, err)
	}
	testBothBackends(t, ctx, client)
	t.Run("stortor-partial-cache", func(t *testing.T) {
		checkPartialCache(t, ctx, client, func(child string) {
			if err := os.Remove(filepath.Join(repository, "blocks", child)); err != nil {
				t.Fatal(err)
			}
		})
	})
}

func testBothBackends(t *testing.T, ctx context.Context, stortorClient *storage.Client) {
	t.Helper()
	endpoint := os.Getenv("BONAFILE_TEST_KUBO_API")
	if endpoint == "" {
		return
	}
	kubo, err := ipfs.NewKubo(endpoint, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("kubo-partial-cache", func(t *testing.T) {
		checkPartialCache(t, ctx, kubo, func(child string) {
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/api/v0/block/rm?arg="+url.QueryEscape(child), nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK {
				t.Fatalf("remove Kubo child: %s", response.Status)
			}
		})
	})
	service, err := project.New(t.TempDir(), storage.NewRouter(stortorClient, kubo))
	if err != nil {
		t.Fatal(err)
	}
	for _, backend := range []string{storage.IPFS, storage.StorTor} {
		t.Run(backend+"-project", func(t *testing.T) {
			source := t.TempDir()
			path := filepath.Join(source, "source.txt")
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			createContext, _ := storage.WithBackend(ctx, backend)
			root, err := service.Create(createContext, backend, source)
			if err != nil || storage.BackendForCID(root) != backend {
				t.Fatalf("base on %s: %q, %v", backend, root, err)
			}
			if err := os.WriteFile(path, []byte("follow-up"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := service.Stage(ctx, backend, []string{"source.txt"}, false, false); err != nil {
				t.Fatal(err)
			}
			commit, err := service.Commit(ctx, backend, "update source", "", false)
			if err != nil {
				t.Fatal(err)
			}
			change, err := service.PublishCommit(ctx, backend, commit.ID, []string{root})
			if err != nil || storage.BackendForCID(change) != backend {
				t.Fatalf("commit on %s: %q, %v", backend, change, err)
			}
		})
	}
}

type localCacheFixture interface {
	AddDirectory(context.Context, string) (string, error)
	Unpin(context.Context, string) error
	Links(context.Context, string, string) (map[string]string, error)
	HasLocalRoot(context.Context, string) (bool, error)
	HasCompleteLocal(context.Context, string) (bool, error)
}

func checkPartialCache(t *testing.T, ctx context.Context, cache localCacheFixture, removeChild func(string)) {
	t.Helper()
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "missing.txt"), []byte(t.Name()+" only child"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := cache.AddDirectory(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	if complete, err := cache.HasCompleteLocal(ctx, root); err != nil || !complete {
		t.Fatalf("complete cache: %v, %v", complete, err)
	}
	links, err := cache.Links(ctx, root, ".")
	if err != nil || links["missing.txt"] == "" {
		t.Fatalf("cache child: %v, %v", links, err)
	}
	if err := cache.Unpin(ctx, root); err != nil {
		t.Fatal(err)
	}
	removeChild(links["missing.txt"])
	if present, err := cache.HasLocalRoot(ctx, root); err != nil || !present {
		t.Fatalf("cached root: %t, %v", present, err)
	}
	if complete, err := cache.HasCompleteLocal(ctx, root); err != nil || complete {
		t.Fatalf("partial cache: %t, %v", complete, err)
	}
}
