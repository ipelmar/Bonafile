package localapi_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestIgnoreRulesApplyToCreateCloneStatusAndStage(t *testing.T) {
	svc, _, _ := fixture(t)
	ctx := t.Context()
	workspace := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		file := filepath.Join(workspace, name)
		must(t, os.MkdirAll(filepath.Dir(file), 0700))
		must(t, os.WriteFile(file, []byte(content), 0600))
	}
	write(".gitignore", "node_modules/\n.env\n*.log\nbuild/\n")
	write("README.md", "hello\n")
	write("src/main.txt", "code\n")
	write("node_modules/dependency/index.js", "ignored")
	write(".env", "do not publish")
	write("debug.log", "ignored")
	write("build/output", "ignored")
	must(t, os.Symlink("missing", filepath.Join(workspace, "node_modules", "link")))
	base, err := svc.Create(ctx, "ignored", workspace)
	must(t, err)
	parent := t.TempDir()
	_, err = svc.Download(ctx, "ignored@copy", parent, []string{base})
	must(t, err)
	for _, name := range []string{"node_modules", ".env", "debug.log", "build"} {
		if _, err := os.Lstat(filepath.Join(parent, "ignored@copy", name)); !os.IsNotExist(err) {
			t.Fatalf("ignored path cloned: %s (%v)", name, err)
		}
	}
	assertText(t, filepath.Join(parent, "ignored@copy", "README.md"), "hello\n")
	assertText(t, filepath.Join(parent, "ignored@copy", ".gitignore"), "node_modules/\n.env\n*.log\nbuild/\n")
	status, err := svc.WorkStatus(ctx, "ignored")
	must(t, err)
	if len(status.Unstaged) != 0 {
		t.Fatalf("ignored files dirtied checkout: %+v", status)
	}

	// New rules never hide modifications or deletions of existing tracked files.
	write(".gitignore", "node_modules/\n.env\n*.log\nsrc/\nREADME.md\n")
	write("src/main.txt", "edited\n")
	write("src/ignored.txt", "untracked")
	must(t, os.Remove(filepath.Join(workspace, "README.md")))
	status, err = svc.WorkStatus(ctx, "ignored")
	must(t, err)
	var paths []string
	for _, change := range status.Unstaged {
		paths = append(paths, change.Path)
	}
	if !slices.Contains(paths, "src/main.txt") || !slices.Contains(paths, "README.md") || slices.Contains(paths, "src/ignored.txt") {
		t.Fatalf("bad tracked paths: %v", paths)
	}
	must(t, svc.Stage(ctx, "ignored", nil, true, false))
	// A staged deletion is still tracked: re-creating the ignored path must
	// appear as an unstaged addition rather than disappearing from status.
	write("README.md", "reintroduced\n")
	status, err = svc.WorkStatus(ctx, "ignored")
	must(t, err)
	var unstaged []string
	for _, change := range status.Unstaged {
		unstaged = append(unstaged, change.Path)
	}
	if !slices.Contains(unstaged, "README.md") {
		t.Fatalf("tracked path hidden after staged deletion: %v", unstaged)
	}
	must(t, svc.Stage(ctx, "ignored", nil, true, false))
	commit, err := svc.Commit(ctx, "ignored", "Keep tracking existing files", "", false)
	must(t, err)
	head, err := svc.PublishCommit(ctx, "ignored", commit.ID, []string{base})
	must(t, err)
	_, err = svc.Download(ctx, "ignored@updated", parent, []string{base, head})
	must(t, err)
	assertText(t, filepath.Join(parent, "ignored@updated", "src", "main.txt"), "edited\n")
	if _, err := os.Stat(filepath.Join(parent, "ignored@updated", "src", "ignored.txt")); !os.IsNotExist(err) {
		t.Fatal("stage-all published ignored file")
	}
	// A clone must retain tracked files even when its downloaded rules ignore them.
	status, err = svc.WorkStatus(ctx, "ignored@updated")
	must(t, err)
	if len(status.Unstaged) != 0 {
		t.Fatalf("cloned tracked file hidden by ignore: %+v", status)
	}
}

func TestCheckoutDoesNotOverwriteIgnoredFiles(t *testing.T) {
	svc, workspace, base := fixture(t)
	ctx := t.Context()
	must(t, os.WriteFile(filepath.Join(workspace, ".gitignore"), []byte("local.txt\n"), 0600))
	must(t, svc.Stage(ctx, "demo", nil, true, false))
	commit, err := svc.Commit(ctx, "demo", "Ignore local data", "", false)
	must(t, err)
	withIgnore, err := svc.PublishCommit(ctx, "demo", commit.ID, []string{base})
	must(t, err)
	parent := t.TempDir()
	_, err = svc.Download(ctx, "demo@working", parent, []string{base, withIgnore})
	must(t, err)
	checkout := filepath.Join(parent, "demo@working")
	must(t, os.WriteFile(filepath.Join(checkout, "local.txt"), []byte("keep my private data"), 0600))
	// A target repository can legitimately track a path that this checkout ignores.
	target := t.TempDir()
	must(t, os.WriteFile(filepath.Join(target, "local.txt"), []byte("incoming"), 0600))
	targetCID, err := svc.Create(ctx, "target", target)
	must(t, err)
	if _, err := svc.CheckoutBranch(ctx, "demo@working", "demo@incoming", []string{targetCID}); err == nil {
		t.Fatal("checkout overwrote ignored file")
	}
	assertText(t, filepath.Join(checkout, "local.txt"), "keep my private data")
	assertText(t, filepath.Join(checkout, "src", "x.txt"), "original\n")
	status, err := svc.WorkStatus(ctx, "demo@working")
	must(t, err)
	if len(status.Unstaged) != 0 {
		t.Fatalf("failed checkout changed working state: %+v", status)
	}
}
