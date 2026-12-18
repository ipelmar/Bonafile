package localapi_test

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ipelmar/bonafile/src/ipfs"
	"github.com/ipelmar/bonafile/src/project"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func fixture(t *testing.T) (*project.Service, string, string) {
	t.Helper()
	root := t.TempDir()
	store, err := ipfs.NewKubo("http://127.0.0.1:5001", &http.Client{Transport: handlerTransport{&testKubo{objects: map[string]map[string][]byte{}}}})
	must(t, err)
	svc, err := project.New(filepath.Join(root, "registry"), store)
	must(t, err)
	work := filepath.Join(root, "demo")
	must(t, os.MkdirAll(filepath.Join(work, "src"), 0700))
	must(t, os.WriteFile(filepath.Join(work, "src", "x.txt"), []byte("original\n"), 0600))
	cid, err := svc.Create(t.Context(), "demo", work)
	must(t, err)
	return svc, work, cid
}

func assertText(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	must(t, err)
	if string(b) != want {
		t.Fatalf("%s: got %q want %q", path, b, want)
	}
}

func TestRestorePreservesShellAndIndex(t *testing.T) {
	svc, work, _ := fixture(t)
	ctx := t.Context()
	t.Chdir(filepath.Join(work, "src"))
	must(t, os.WriteFile("x.txt", []byte("staged\n"), 0600))
	must(t, svc.Stage(ctx, "demo", nil, true, false))
	must(t, os.WriteFile("x.txt", []byte("unstaged\n"), 0600))
	must(t, os.WriteFile("other.txt", []byte("leave me"), 0600))
	backup, err := svc.RestoreWithBackup(ctx, "demo", []string{"src/x.txt"}, false, false)
	must(t, err)
	assertText(t, filepath.Join(backup, "src", "x.txt"), "unstaged\n")
	info, err := os.Stat("x.txt")
	must(t, err)
	if info.Mode().Perm() != 0600 {
		t.Fatal("changed file permissions")
	}
	unused, err := svc.RestoreWithBackup(ctx, "demo", []string{"src/x.txt"}, false, false)
	must(t, err)
	if unused != "" {
		t.Fatal("unexpected backup for unmodified file")
	}
	assertText(t, "x.txt", "staged\n")
	assertText(t, "other.txt", "leave me")
	status, err := svc.WorkStatus(ctx, "demo")
	must(t, err)
	if len(status.Staged) != 1 || len(status.Unstaged) != 1 {
		t.Fatalf("%+v", status)
	}
}

func TestCloneRecovery(t *testing.T) {
	svc, work, cid := fixture(t)
	clone := func() (int, error) { return svc.Download(t.Context(), "demo", filepath.Dir(work), []string{cid}) }
	code, err := clone()
	must(t, err)
	if code != project.Current {
		t.Fatal(code)
	}
	must(t, os.RemoveAll(work))
	code, err = clone()
	must(t, err)
	if code != project.Updated {
		t.Fatal(code)
	}
	assertText(t, filepath.Join(work, "src", "x.txt"), "original\n")
	_, err = svc.WorkStatus(t.Context(), "demo")
	must(t, err)
}

func TestCloneRefusesUnrelatedDestination(t *testing.T) {
	svc, work, cid := fixture(t)
	parent := filepath.Dir(work)
	for _, folder := range []bool{true, false} {
		dest := filepath.Join(parent, "taken")
		if folder {
			must(t, os.Mkdir(dest, 0700))
		} else {
			must(t, os.WriteFile(dest, []byte("local"), 0600))
		}
		_, err := svc.Download(t.Context(), "taken", parent, []string{cid})
		if err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Fatal(err)
		}
		if !folder {
			assertText(t, dest, "local")
		}
		must(t, os.Remove(dest))
	}
}

func TestRestoreRollsBackOnNonemptyDirectory(t *testing.T) {
	svc, work, _ := fixture(t)
	extra := filepath.Join(work, "extra")
	must(t, os.MkdirAll(filepath.Join(extra, ".git"), 0700))
	must(t, os.WriteFile(filepath.Join(extra, ".git", "config"), []byte("config"), 0600))
	must(t, os.WriteFile(filepath.Join(extra, "a.txt"), []byte("draft"), 0600))
	file := filepath.Join(work, "src", "x.txt")
	must(t, os.WriteFile(file, []byte("edited"), 0600))
	if err := svc.Restore(t.Context(), "demo", nil, true, false); err == nil {
		t.Fatal("removed nested metadata")
	}
	assertText(t, file, "edited")
	assertText(t, filepath.Join(extra, "a.txt"), "draft")
	assertText(t, filepath.Join(extra, ".git", "config"), "config")
}

func TestBranchRecoveryAfterRegistryLoss(t *testing.T) {
	svc, work, cid := fixture(t)
	ctx := t.Context()
	switchTo := func(from, to string, history ...string) error {
		_, err := svc.CheckoutBranch(ctx, from, to, history)
		return err
	}
	t.Chdir(work)
	must(t, switchTo("demo", "demo@dev", cid))
	must(t, os.WriteFile("draft.txt", []byte("mine"), 0600))
	if err := switchTo("demo@dev", "demo", cid); !errors.Is(err, project.ErrUnsaved) {
		t.Fatal(err)
	}
	must(t, svc.Stage(ctx, "demo@dev", nil, true, false))
	_, err := svc.Commit(ctx, "demo@dev", "draft", "saved", false)
	must(t, err)
	must(t, switchTo("demo@dev", "demo", cid))
	if _, err := os.Stat("draft.txt"); !os.IsNotExist(err) {
		t.Fatal("file still on main")
	}
	must(t, os.Remove(filepath.Join(filepath.Dir(work), "registry", "demo@dev", "checkout.json")))
	if err := switchTo("demo", "demo@dev", "different"); err == nil {
		t.Fatal("expected divergent history error")
	}
	must(t, switchTo("demo", "demo@dev", cid))
	assertText(t, "draft.txt", "mine")
	status, err := svc.WorkStatus(ctx, "demo@dev")
	must(t, err)
	if len(status.Commits) != 1 || status.Commits[0].Description != "saved" {
		t.Fatal(status)
	}
}

func TestRestoreFolderToFileAndBack(t *testing.T) {
	svc, work, _ := fixture(t)
	ctx := t.Context()
	src := filepath.Join(work, "src")
	must(t, os.RemoveAll(src))
	must(t, os.WriteFile(src, []byte("replacement"), 0600))
	backup, err := svc.RestoreWithBackup(ctx, "demo", nil, true, false)
	must(t, err)
	assertText(t, filepath.Join(backup, "src"), "replacement")
	assertText(t, filepath.Join(src, "x.txt"), "original\n")
	must(t, os.RemoveAll(src))
	must(t, os.WriteFile(src, []byte("staged file"), 0600))
	must(t, svc.Stage(ctx, "demo", nil, true, false))
	must(t, os.Remove(src))
	must(t, os.MkdirAll(filepath.Join(src, "nested"), 0700))
	must(t, os.WriteFile(filepath.Join(src, "nested", "draft"), []byte("recover me"), 0600))
	second, err := svc.RestoreWithBackup(ctx, "demo", nil, true, false)
	must(t, err)
	assertText(t, filepath.Join(second, "src", "nested", "draft"), "recover me")
	assertText(t, src, "staged file")
	assertText(t, filepath.Join(backup, "src"), "replacement")
}

func TestMistypedPathLeavesAllChangesAlone(t *testing.T) {
	svc, work, _ := fixture(t)
	file := filepath.Join(work, "src", "x.txt")
	must(t, os.WriteFile(file, []byte("draft"), 0600))
	paths := []string{"src/x.txt", "typo"}
	if err := svc.Stage(t.Context(), "demo", paths, false, false); err == nil {
		t.Fatal("staged invalid selection")
	}
	if err := svc.Restore(t.Context(), "demo", paths, false, false); err == nil {
		t.Fatal("restored invalid selection")
	}
	assertText(t, file, "draft")
	status, err := svc.WorkStatus(t.Context(), "demo")
	must(t, err)
	if len(status.Staged) != 0 || len(status.Unstaged) != 1 {
		t.Fatal(status)
	}
}

func TestCheckoutReconcilesAcceptedPrefixWhileAway(t *testing.T) {
	svc, work, base := fixture(t)
	ctx := t.Context()
	branch := "demo@dev"
	_, err := svc.CheckoutBranch(ctx, "demo", branch, []string{base})
	must(t, err)
	var accepted string
	for _, file := range []string{"first.txt", "second.txt"} {
		must(t, os.WriteFile(filepath.Join(work, file), []byte(file), 0600))
		must(t, svc.Stage(ctx, branch, nil, true, false))
		commit, err := svc.Commit(ctx, branch, file, "", false)
		must(t, err)
		if accepted == "" {
			accepted, err = svc.PublishCommit(ctx, branch, commit.ID, []string{base})
			must(t, err)
			must(t, svc.ConfirmCommit(branch, commit.ID, accepted))
		}
	}
	_, err = svc.CheckoutBranch(ctx, branch, "demo", []string{base})
	must(t, err)
	_, err = svc.CheckoutBranch(ctx, "demo", branch, []string{base, accepted})
	must(t, err)
	status, err := svc.WorkStatus(ctx, branch)
	must(t, err)
	if len(status.Commits) != 1 || len(status.Changes) != 2 || status.Changes[1] != accepted {
		t.Fatal(status)
	}
	for _, file := range []string{"first.txt", "second.txt"} {
		assertText(t, filepath.Join(work, file), file)
	}
}
