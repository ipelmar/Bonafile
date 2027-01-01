package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecoverySettingPersistsAndControlsJournal(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		s, d, path := newUpdateFixture(t, "foo\n", "bar\n", "@@ -1 +1 @@\n-foo\n+bar\n")
		initial, err := s.Settings()
		if err != nil || initial.RecoverInterruptedUpdates {
			t.Fatalf("default=%+v %v", initial, err)
		}
		if err := s.SaveSettings(LocalSettings{RecoverInterruptedUpdates: enabled}); err != nil {
			t.Fatal(err)
		}
		restarted, err := New(s.dir, s.store)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := restarted.Settings()
		if err != nil || saved.RecoverInterruptedUpdates != enabled {
			t.Fatalf("saved=%+v %v", saved, err)
		}
		// Leave an existing journal filename to demonstrate that only durable
		// updates attempt journal creation. Public operations recover real journals
		// through readDetails before reaching this method.
		state := t.TempDir()
		if err := os.WriteFile(filepath.Join(state, updateJournalName), []byte("occupied"), 0600); err != nil {
			t.Fatal(err)
		}
		err = restarted.update(t.Context(), state, d, []string{"base", "update"}, Resolution{})
		info, _ := os.Stat(path)
		if !singleLink(info) {
			t.Skip("requires direct updates")
		}
		if enabled && err == nil {
			t.Fatal("durable mode ignored existing journal")
		}
		if !enabled && err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		want := "bar\n"
		if enabled {
			want = "foo\n"
		}
		if string(data) != want {
			t.Fatalf("file=%q", data)
		}
	}
}
