package localapi_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ipelmar/bonafile/src/ipfs"
	"github.com/ipelmar/bonafile/src/localapi"
	"github.com/ipelmar/bonafile/src/project"
)

func TestPrivateProject(t *testing.T) {
	kubo := &testKubo{objects: map[string]map[string][]byte{}, useCIDv0: true}
	store, err := ipfs.NewKubo("http://127.0.0.1:5001", &http.Client{Transport: handlerTransport{kubo}})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	service, err := project.New(filepath.Join(root, "registry"), store)
	if err != nil {
		t.Fatal(err)
	}
	handler := localapi.New(service, nil, 20*time.Second)
	call := func(route, key string, data map[string]any, success bool) map[string]any {
		t.Helper()
		body, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/"+route, bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Bonafile-Project-Key", key)
		reply := httptest.NewRecorder()
		handler.ServeHTTP(reply, request)
		if (reply.Code == http.StatusOK) != success {
			t.Fatalf("%s returned %d: %s", route, reply.Code, reply.Body)
		}
		var result map[string]any
		if err := json.Unmarshal(reply.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	const password = "a strong test password"
	const label = "Hidden repository"
	const filename = "hidden-notes.txt"
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(work, filename)
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("Secret source code")
	if err := os.WriteFile(filepath.Join(work, "secret.bin"), []byte{0, 1, 2, 255}, 0600); err != nil {
		t.Fatal(err)
	}
	created := call("upload", "", map[string]any{"name": label, "path": work, "private": true, "password": password}, true)
	name, base := created["name"].(string), created["ipfsCID"].(string)
	if !project.IsPrivate(name) {
		t.Fatal("expected an opaque private project ID")
	}
	query := map[string]any{"changes": []string{base}, "file_name": filename}
	call("get_file", "", query, false)
	call("unlock_project", "", map[string]any{"name": name, "password": "the wrong password"}, false)
	unlocked := call("unlock_project", "", map[string]any{"name": name, "password": password}, true)
	if unlocked["label"] != label {
		t.Fatal("wrong name after unlock")
	}
	key := unlocked["key"].(string)
	if got := call("get_file", key, query, true)["file"]; got != "Secret source code" {
		t.Fatalf("unexpected unlocked content %v", got)
	}
	branch := call("create_private_label", key, map[string]any{"name": "Hidden branch"}, true)["name"].(string)
	if got := call("private_label", key, map[string]any{"name": name + "@" + branch}, true)["label"]; got != "Hidden branch" {
		t.Fatal("branch label did not decrypt")
	}
	write("Updated secret source code")
	call("stage_changes", key, map[string]any{"name": name, "all": true}, true)
	commit := call("commit_changes", key, map[string]any{"name": name, "commit_message": "Hidden title", "description": "Hidden description"}, true)["commit"].(map[string]any)
	upload := map[string]any{"name": name, "commit_id": commit["id"], "changes": []string{base}}
	call("publish_commit", "", upload, false)
	cid := call("publish_commit", key, upload, true)["ipfsCID"].(string)
	call("get_patch_info", "", map[string]any{"patch": cid}, false)
	info := call("get_patch_info", key, map[string]any{"patch": cid}, true)["info"].(map[string]any)
	if info["description"] != "Hidden description" {
		t.Fatal("commit description did not decrypt")
	}
	query["changes"] = []string{base, cid}
	archiveRequest := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/download_project_archive",
		bytes.NewBufferString(`{"changes":["`+base+`","`+cid+`"],"file_name":"private"}`))
	archiveRequest.Header.Set("Content-Type", "application/json")
	archiveRequest.Header.Set("X-Bonafile-Project-Key", key)
	archiveReply := httptest.NewRecorder()
	handler.ServeHTTP(archiveReply, archiveRequest)
	if archiveReply.Code != http.StatusOK {
		t.Fatalf("archive failed: %s", archiveReply.Body)
	}
	archive, err := zip.NewReader(bytes.NewReader(archiveReply.Body.Bytes()), int64(archiveReply.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	binaryFound := false
	for _, entry := range archive.File {
		if entry.Name != "secret.bin" {
			continue
		}
		binaryFound = true
		file, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil || !bytes.Equal(data, []byte{0, 1, 2, 255}) {
			t.Fatalf("archive corrupted binary data: %v, %v", data, err)
		}
	}

	if !binaryFound {
		t.Fatal("binary missing from ZIP")
	}
	if got := call("get_file", key, query, true)["file"]; got != "Updated secret source code" {
		t.Fatalf("unexpected unlocked content %v", got)
	}
	for _, files := range kubo.objects {
		for path, data := range files {
			for _, secret := range []string{filename, "secret.bin", "patch_json.json", "proposal.json", label, "Hidden branch", "Hidden title", "Hidden description", "Secret source code", "Updated secret source code", password} {
				if bytes.Contains(data, []byte(secret)) || bytes.Contains([]byte(path), []byte(secret)) {
					t.Fatalf("plaintext reached IPFS: %q", secret)
				}
			}
		}
	}
	// Corrupt every encrypted entry in the latest patch. The fake store allows
	// this to exercise authentication independently of IPFS hash verification.
	for name, data := range kubo.objects[cid] {
		if len(data) > 28 {
			data[len(data)-1] ^= 1
			kubo.objects[cid][name] = data
		}
	}
	call("get_file", key, query, false)

}
