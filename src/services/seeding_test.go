package services

import (
	"reflect"
	"testing"
)

func TestUniqueCIDsPreservesFirstOccurrence(t *testing.T) {
	got := uniqueCIDs([]string{"a", "", "b"}, []string{"b", "c", "a"})
	want := []string{"a", "b", "c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("uniqueCIDs() = %v, want %v", got, want)
	}
}

func TestSeedingEnabled(t *testing.T) {
	tests := []struct {
		name  string
		state selections
		want  bool
	}{
		{name: "empty", state: selections{Projects: map[string][]string{}}, want: false},
		{name: "web app", state: selections{WebApp: true}, want: true},
		{name: "project history", state: selections{Projects: map[string][]string{"demo": {"cid"}}}, want: true},
		{name: "empty project selection", state: selections{Projects: map[string][]string{"demo": {}}}, want: false},
		{name: "pending orphan cleanup", state: selections{Orphaned: []string{"cid"}}, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := seedingEnabled(test.state); got != test.want {
				t.Fatalf("seedingEnabled() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestProjectSelectionName(t *testing.T) {
	projectName, ok := projectSelectionName("project:demo@feature")
	if !ok || projectName != "demo@feature" {
		t.Fatalf("projectSelectionName() = %q, %t", projectName, ok)
	}
	if projectName, ok := projectSelectionName("project:"); ok || projectName != "" {
		t.Fatalf("empty project selection = %q, %t; want empty, false", projectName, ok)
	}
	if projectName, ok := projectSelectionName("webapp"); ok || projectName != "" {
		t.Fatalf("non-project service = %q, %t; want empty, false", projectName, ok)
	}
}

func TestSeedingSelectionsRoundTrip(t *testing.T) {
	path := t.TempDir() + "/config/seeding.json"
	want := selections{
		WebApp:   true,
		Projects: map[string][]string{"demo": {"cid-a", "cid-b"}},
		Orphaned: []string{"cid-old"},
	}
	if err := saveSelections(path, want); err != nil {
		t.Fatalf("saveSelections() error = %v", err)
	}
	got, err := loadSelections(path)
	if err != nil {
		t.Fatalf("loadSelections() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadSelections() = %#v, want %#v", got, want)
	}
}

func TestWebOriginsForCID(t *testing.T) {
	configured := []string{"http://localhost:3000"}
	got := webOriginsForCID("bafy-test", configured)
	want := []string{
		"http://localhost:3000",
		"http://bafy-test.ipfs.localhost:8080",
		"http://bafy-test.ipfs.localhost",
		"https://bafy-test.ipfs.dweb.link",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("webOriginsForCID() = %v, want %v", got, want)
	}
	got[0] = "changed"
	if configured[0] != "http://localhost:3000" {
		t.Fatal("webOriginsForCID() modified the caller's origins")
	}
}
