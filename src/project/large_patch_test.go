package project

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ipelmar/bonafile/src/patch"
)

type largePatchStore struct {
	objects map[string]string
}

func (store *largePatchStore) CatPath(_ context.Context, identifier, name string, destination io.Writer) error {
	content, ok := store.objects[identifier+"/"+name]
	if !ok {
		return os.ErrNotExist
	}
	_, err := io.WriteString(destination, content)
	return err
}

func (*largePatchStore) Links(context.Context, string, string) (map[string]string, error) {
	return nil, nil
}

func (*largePatchStore) AddDirectory(context.Context, string) (string, error) {
	return "", os.ErrInvalid
}

func TestReplaceCheckoutAppliesPatchAcross200ExistingFiles(t *testing.T) {
	t.Run("apply", func(t *testing.T) { runLargePatch(t, false) })
	t.Run("update", func(t *testing.T) { runLargePatch(t, true) })
}

func runLargePatch(t *testing.T, fullUpdate bool) {
	const fileCount = 200
	const updateCount = 8
	const repeatedLines = 2048
	const baseCID = "large-patch-base"
	baseContent := strings.Repeat("unchanged source line\n", repeatedLines) + "revision-00\n" + strings.Repeat("unchanged tail line\n", repeatedLines)
	baseHash := contentHash(baseContent)
	objects := map[string]string{
		baseCID + "/patch_json.json":              largePatchManifest(fileCount, "+", baseHash, "", true),
		baseCID + "/changes/" + baseHash + ".txt": baseContent,
	}
	updateCIDs := make([]string, updateCount)
	updatedContent := baseContent
	previousLine := "revision-00"
	for index := range updateCount {
		updateCID := fmt.Sprintf("large-patch-update-%02d", index)
		nextLine := fmt.Sprintf("revision-%02d", index+1)
		nextContent := strings.Replace(updatedContent, previousLine+"\n", nextLine+"\n", 1)
		delta := fmt.Sprintf("@@ -%d,1 +%d,1 @@\n-%s\n+%s\n", repeatedLines+1, repeatedLines+1, previousLine, nextLine)
		deltaHash := contentHash(delta)
		objects[updateCID+"/patch_json.json"] = largePatchManifest(fileCount, "?", deltaHash, contentHash(nextContent), false)
		objects[updateCID+"/changes/"+deltaHash+".txt"] = delta
		updateCIDs[index] = updateCID
		updatedContent, previousLine = nextContent, nextLine
	}
	store := &largePatchStore{objects: objects}
	registry := filepath.Join(t.TempDir(), "registry")
	workspace := filepath.Join(t.TempDir(), "existing-project")
	if err := os.MkdirAll(filepath.Join(workspace, "src"), 0755); err != nil {
		t.Fatal(err)
	}
	for index := range fileCount {
		name := filepath.Join(workspace, "src", largePatchFilename(index))
		if err := os.WriteFile(name, []byte(baseContent), 0644); err != nil {
			t.Fatal(err)
		}
	}
	service, err := New(registry, store)
	if err != nil {
		t.Fatal(err)
	}
	projectDetails := details{Name: "large-project", Path: workspace, Changes: []string{baseCID}}
	fullCommitPath := append([]string{baseCID}, updateCIDs...)
	stateDirectory := filepath.Join(workspace, ".patches")
	if err := os.MkdirAll(stateDirectory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeDetails(stateDirectory, projectDetails); err != nil {
		t.Fatal(err)
	}
	if err := service.AttachCheckout(projectDetails.Name, workspace); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if fullUpdate {
		err = service.Update(t.Context(), projectDetails.Name, fullCommitPath, Resolution{})
	} else {
		info, errStat := os.Stat(filepath.Join(workspace, "src", largePatchFilename(0)))
		if errStat != nil {
			t.Fatal(errStat)
		}
		if !singleLink(info) {
			t.Skip("direct writes require link count support")
		}
		history, baseTree, targetTree, loadErr := service.historyTrees(t.Context(), projectDetails, fullCommitPath)
		if loadErr != nil {
			t.Fatal(loadErr)
		}
		projectDetails.Changes = fullCommitPath
		started = time.Now()
		var handled bool
		handled, err = service.applyInPlaceTextChanges(t.Context(), stateDirectory, projectDetails, history, baseTree, targetTree, patch.Changed(baseTree, targetTree))
		if !handled && err == nil {
			t.Fatal("expected direct edits")
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	applyTime := time.Since(started)
	for index := range fileCount {
		name := filepath.Join(workspace, "src", largePatchFilename(index))
		content, err := os.ReadFile(name)
		if err != nil || string(content) != updatedContent {
			t.Fatalf("updated file %d has incorrect content: read error %v", index, err)
		}
	}
	t.Logf("applied %d sequential patches to %d existing files (%d MiB of reconstructed text) in %s", updateCount, fileCount, fileCount*len(updatedContent)/(1<<20), applyTime)
}

func largePatchManifest(fileCount int, sign, payloadHash, contentHash string, addSourceFolder bool) string {
	var manifest strings.Builder
	if addSourceFolder {
		manifest.WriteString(`{"changed_folders":[{"sign":"+","path":"src"}],"changed_files":{"src":[`)
	} else {
		manifest.WriteString(`{"changed_folders":[],"changed_files":{"src":[`)
	}
	for index := range fileCount {
		if index > 0 {
			manifest.WriteByte(',')
		}
		fmt.Fprintf(&manifest, `{"sign":%q,"new_name":%q,"hash":%q`, sign, largePatchFilename(index), payloadHash)
		if contentHash != "" {
			fmt.Fprintf(&manifest, `,"content_hash":%q`, contentHash)
		}
		manifest.WriteByte('}')
	}
	manifest.WriteString(`]}}`)
	return manifest.String()
}

func largePatchFilename(index int) string {
	return fmt.Sprintf("file-%03d.txt", index)
}

func contentHash(content string) string {
	digest := sha256.Sum256([]byte(content))
	return hex.EncodeToString(digest[:])
}
