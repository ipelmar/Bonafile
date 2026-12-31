package tests

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ipelmar/bonafile/src/ipfs"
	"github.com/ipelmar/bonafile/src/project"
)

func TestKuboRemoteHistoryRepair(t *testing.T) {
	sourceEndpoint := os.Getenv("BONAFILE_TEST_KUBO_SOURCE")
	cacheEndpoint := os.Getenv("BONAFILE_TEST_KUBO_CACHE")
	if sourceEndpoint == "" || cacheEndpoint == "" {
		t.Skip("set BONAFILE_TEST_KUBO_SOURCE and BONAFILE_TEST_KUBO_CACHE to connected test nodes")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	source, err := ipfs.NewKubo(sourceEndpoint, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := ipfs.NewKubo(cacheEndpoint, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "file.txt"), []byte(folder), 0600); err != nil {
		t.Fatal(err)
	}
	identifier, err := source.AddDirectory(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	if complete, err := cache.HasCompleteLocal(ctx, identifier); err != nil || complete {
		t.Fatalf("cold local cache: %t, %v", complete, err)
	}
	service, err := project.New(t.TempDir(), cache)
	if err != nil {
		t.Fatal(err)
	}
	results, err := service.FetchMissingHistory(ctx, []string{identifier, identifier})
	if err != nil || len(results) != 1 || results[0].State != "fetched" {
		t.Fatalf("Kubo history repair: %v, %v", results, err)
	}
	if pinned, err := cache.IsPinned(ctx, identifier); err != nil || pinned {
		t.Fatalf("repaired remote CID pin = %t, %v", pinned, err)
	}
	results, err = service.FetchMissingHistory(ctx, []string{identifier})
	if err != nil || len(results) != 1 || results[0].State != "cached" {
		t.Fatalf("repeated Kubo history repair: %v, %v", results, err)
	}
}
