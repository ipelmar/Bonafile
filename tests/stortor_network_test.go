package tests

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ipelmar/bonafile/src/project"
	"github.com/ipelmar/bonafile/src/storage"
)

func TestStorTorRemoteDirectory(t *testing.T) {
	senderSocket, receiverSocket := os.Getenv("STORTOR_SENDER_SOCKET"), os.Getenv("STORTOR_RECEIVER_SOCKET")
	if senderSocket == "" || receiverSocket == "" {
		t.Skip("set sender and receiver StorTor sockets on the same Bettor network")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	sender, err := storage.New(senderSocket)
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := storage.New(receiverSocket)
	if err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	if err := os.Mkdir(filepath.Join(source, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	payload := []byte("Bonafile directory transfer " + filepath.Base(source) + time.Now().String())
	if err := os.WriteFile(filepath.Join(source, "nested", "patch.txt"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	identifier, err := sender.AddDirectory(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	if exists, err := receiver.HasLocalRoot(ctx, identifier); err != nil || exists {
		t.Fatalf("unexpected starting local block state: %t, %v", exists, err)
	}
	senderID, err := sender.Identity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for {
		providers, err := receiver.FindProviders(ctx, identifier, 20)
		if _, advertised := providers[senderID.ID]; err == nil && advertised {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("sender did not advertise %s: %v", identifier, err)
		case <-time.After(250 * time.Millisecond):
		}
	}
	local, err := receiver.Identity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	observed, err := storage.NewRouter(receiver, nil).ConfirmRemoteCopies(ctx, identifier, local.ID)
	if err != nil || observed == nil || observed.Confirmed != 1 {
		t.Fatalf("confirmed remote copies = %v, %v", observed, err)
	}
	registry, err := project.New(t.TempDir(), receiver)
	if err != nil {
		t.Fatal(err)
	}
	result, err := registry.FetchMissingHistory(ctx, []string{identifier})
	if err != nil || len(result) != 1 || result[0].State != "fetched" {
		t.Fatalf("remote history repair: %v, %v", result, err)
	}
	if directory := os.Getenv("STORTOR_TEST_RECEIVER_REPOSITORY"); directory != "" {
		links, err := receiver.Links(ctx, identifier, "nested")
		if err != nil || links["patch.txt"] == "" {
			t.Fatalf("find nested child: %v, %v", links, err)
		}
		if err := os.Remove(filepath.Join(directory, "blocks", links["patch.txt"])); err != nil {
			t.Fatal(err)
		}
		result, err := registry.FetchMissingHistory(ctx, []string{identifier})
		if err != nil || len(result) != 1 || result[0].State != "fetched" {
			t.Fatalf("partially cached history repair: %v, %v", result, err)
		}
	}
	var downloaded bytes.Buffer
	if err := receiver.CatPath(ctx, identifier, "nested/patch.txt", &downloaded); err != nil || !bytes.Equal(downloaded.Bytes(), payload) {
		t.Fatalf("remote file = %q, %v", downloaded.Bytes(), err)
	}
	if pinned, err := receiver.IsPinned(ctx, identifier); err != nil || pinned {
		t.Fatalf("read must leave remote root unpinned: %t, %v", pinned, err)
	}
	if err := receiver.Pin(ctx, identifier); err != nil {
		t.Fatal(err)
	}
	if pinned, err := receiver.IsPinned(ctx, identifier); err != nil || !pinned {
		t.Fatalf("explicitly pinned remote root: %t, %v", pinned, err)
	}
}
