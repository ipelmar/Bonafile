package project

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRecoverInterruptedDirectUpdate(t *testing.T) {
	for _, phase := range []string{"prepared", "partial", "written", "metadata", "local-edit"} {
		t.Run(phase, func(t *testing.T) {
			s, d, path := newUpdateFixture(t, "alpha\nkeep\nomega\n", "ALPHA\nkeep\nOMEGA\n", "@@ -1 +1 @@\n-alpha\n+ALPHA\n@@ -3 +3 @@\n-omega\n+OMEGA\n")
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if !singleLink(info) {
				t.Skip("requires link count support")
			}
			state := t.TempDir()
			if err := writeDetails(state, d); err != nil {
				t.Fatal(err)
			}
			refs := []string{"base", "update"}
			h, base, target, err := s.historyTrees(t.Context(), d, refs)
			if err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(d.Path)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			name := filepath.ToSlash(filepath.Join("src", largePatchFilename(0)))
			update := fileUpdate{path: name}
			var scratch []byte
			if err := update.prepare(t.Context(), root, h, name, base.Files[name], target.Files[name], &scratch); err != nil {
				t.Fatal(err)
			}
			d.Changes = refs
			if err := saveUpdateJournal(state, d, []fileUpdate{update}, base, target); err != nil {
				t.Fatal(err)
			}
			if phase == "partial" {
				if _, err := update.file.WriteAt([]byte("AL"), 0); err != nil {
					t.Fatal(err)
				}
			}
			if phase == "written" || phase == "metadata" {
				for _, edit := range update.edits {
					if _, err := update.file.WriteAt(edit.After, edit.Offset); err != nil {
						t.Fatal(err)
					}
				}
			}
			if phase == "local-edit" {
				if _, err := update.file.WriteAt([]byte("user"), 6); err != nil {
					t.Fatal(err)
				}
			}
			if err := update.file.Sync(); err != nil {
				t.Fatal(err)
			}
			update.file.Close()
			if phase == "metadata" {
				if err := writeDetails(state, d); err != nil {
					t.Fatal(err)
				}
			}
			saved, err := readDetails(state)
			if phase == "local-edit" {
				if err == nil {
					t.Fatal("overwrote concurrent edit")
				}
				if _, err := os.Stat(filepath.Join(state, updateJournalName)); err != nil {
					t.Fatal("lost recovery journal")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(saved.Changes, refs) {
				t.Fatalf("history=%v", saved.Changes)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != "ALPHA\nkeep\nOMEGA\n" {
				t.Fatalf("recovered %q, %v", data, err)
			}
			if _, err := os.Stat(filepath.Join(state, updateJournalName)); !os.IsNotExist(err) {
				t.Fatal("journal not removed")
			}
			if _, err := readDetails(state); err != nil {
				t.Fatal(err)
			}
		})
	}
}
