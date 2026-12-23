package localapi_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ipelmar/bonafile/src/ipfs"
	"github.com/ipelmar/bonafile/src/localapi"
	"github.com/ipelmar/bonafile/src/project"
)

// Exercise the actual Kubo wire adapter and HTTP routes together, without
// depending on a daemon, a wallet, or access to the public IPFS network.
func TestProjectWorkflow(t *testing.T) {
	kubo := &testKubo{objects: map[string]map[string][]byte{
		"LegacyBase": {
			"patch_json.json": []byte(`{
				"changed_folders":[{"sign":"?","path":""},{"sign":"+","path":"nested"},{"sign":"+","path":"nested\\bin"}],
				"changed_files":{"":[{"sign":"+","new_name":"file.txt","old_name":null,"hash":"` + hash([]byte("one\ntwo\nthree\nfour\nfive\n")) + `"}],"nested\\bin":[{"sign":"+","new_name":"a.v1.bin","hash":"` + hash([]byte("AP9C")) + `"}]}
			}`),
			"changes/" + hash([]byte("one\ntwo\nthree\nfour\nfive\n")) + ".txt": []byte("one\ntwo\nthree\nfour\nfive\n"),
			"changes/" + hash([]byte("AP9C")) + ".bin":                          {0, 255, 66},
		},
		"LegacyEdit": {
			"patch_json.json": []byte(`{
				"changed_folders":[{"sign":"?","path":""}],
				"changed_files":{"":[{"sign":"?","new_name":"file.txt","old_name":"file.txt","hash":"` + hash([]byte("zero\none\ntwo\nthree\nfour\nFIVE")) + `"}]}
			}`),
			"changes/" + hash([]byte("zero\none\ntwo\nthree\nfour\nFIVE")) + ".txt": []byte("@@ -0,0 +1 @@\n+zero\n@@ -5 +6 @@\n-five\n+FIVE\n\\\n"),
		},
		"BranchPatch": {
			"patch_json.json": []byte(`{
				"changed_folders":[],
				"changed_files":{"":[{"sign":"+","new_name":"branch.txt","hash":"` + hash([]byte("branch addition\n")) + `"}]}
			}`),
			"changes/" + hash([]byte("branch addition\n")) + ".txt": []byte("branch addition\n"),
		},
		"BranchNext": {
			"patch_json.json": []byte(`{
				"changed_folders":[],
				"changed_files":{"":[{"sign":"?","new_name":"branch.txt","old_name":"branch.txt","hash":"` + hash([]byte("branch changed\n")) + `"}]}
			}`),
			"changes/" + hash([]byte("branch changed\n")) + ".txt": []byte("@@ -1 +1 @@\n-branch addition\n+branch changed\n"),
		},
	}}

	storage, err := ipfs.NewKubo("http://127.0.0.1:5001", &http.Client{Transport: handlerTransport{kubo}})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	state, err := project.New(filepath.Join(root, "state"), storage)
	if err != nil {
		t.Fatal(err)
	}
	api := localapi.New(state, nil, 10*time.Second)
	call := func(route string, input map[string]any, wantStatus int) map[string]any {
		t.Helper()
		method := http.MethodPost
		var body io.Reader
		if input == nil {
			method = http.MethodGet
		} else {
			data, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			body = bytes.NewReader(data)
		}
		req := httptest.NewRequest(method, "http://127.0.0.1:8000/api/"+route, body)
		if input != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		recorder := httptest.NewRecorder()
		api.ServeHTTP(recorder, req)
		resp := recorder.Result()
		defer resp.Body.Close()
		var result map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != wantStatus {
			t.Fatalf("%s returned %d, want %d: %v", route, resp.StatusCode, wantStatus, result)
		}
		return result
	}
	message := func(result map[string]any, want int) {
		t.Helper()
		if result["message"] != float64(want) {
			t.Fatalf("want message %d, got %v", want, result)
		}
	}
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	empty := filepath.Join(root, "empty")
	if err := os.Mkdir(empty, 0700); err != nil {
		t.Fatal(err)
	}
	emptyCID := call("upload", map[string]any{"name": "Empty", "path": empty}, 200)["ipfsCID"].(string)
	emptyTree := call("get_project_files", map[string]any{"changes": []string{emptyCID}}, 200)
	for _, field := range []string{"files", "directories"} {
		if list, ok := emptyTree[field].([]any); !ok || len(list) != 0 {
			t.Fatalf("empty tree %s must be an empty JSON array, got %v", field, emptyTree[field])
		}
	}

	legacy := []map[string]string{{"cid": "LegacyBase"}, {"cid": "LegacyEdit"}}
	message(call("check-project", map[string]any{"name": "Legacy", "changes": legacy}, 200), project.Untracked)
	message(call("download_project", map[string]any{"file_name": "Legacy", "path": root, "changes": legacy}, 200), project.Updated)
	workspace := filepath.Join(root, "Legacy")
	file := filepath.Join(workspace, "file.txt")
	if got := string(read(file)); got != "zero\none\ntwo\nthree\nfour\nFIVE" {
		t.Fatalf("legacy multi-hunk patch produced %q", got)
	}
	binary := read(filepath.Join(workspace, "nested", "bin", "a.v1.bin"))
	if !bytes.Equal(binary, []byte{0, 255, 66}) {
		t.Fatalf("binary checkout = %v", binary)
	}
	result := call("get_file", map[string]any{"file_name": "nested\\bin\\a.v1.bin", "changes": legacy}, 200)
	if result["cid"] != hash(binary) {
		t.Fatalf("unexpected binary link: %v", result)
	}
	list := call("get_project_files", map[string]any{"changes": legacy}, 200)
	if len(list["files"].([]any)) != 4 || len(list["directories"].([]any)) != 2 {
		t.Fatalf("unexpected checkout tree: %v", list)
	}

	for _, tc := range []struct{ cid, delta, want string }{
		{"MiddleEdit", "@@ -3,1 +3,1 @@\n-three\n+THREE\n", "zero\none\ntwo\nTHREE\nfour\nFIVE"},
		{"LastEdit", "@@ -5,1 +5,1 @@\n-five\n+last\n", "combined\n"},
	} {
		key := hash([]byte(tc.delta))
		kubo.objects[tc.cid] = map[string][]byte{"patch_json.json": []byte(`{"changed_folders":[],"changed_files":{"":[{"sign":"?","new_name":"file.txt","old_name":"file.txt","hash":"` + key + `"}]}}`), "changes/" + key + ".txt": []byte(tc.delta)}
		req := map[string]any{"changes": legacy, "source_changes": []string{"LegacyBase", tc.cid}, "commit_message": "Merge file", "inspect_conflicts": true}
		resp := call("create_merge_patch", req, 200)
		if tc.cid == "LastEdit" {
			paths := resp["conflict_paths"].([]any)
			if len(paths) != 1 || paths[0] != "file.txt" {
				t.Fatal(resp)
			}
			req["choices"] = map[string]string{"file.txt": "edit"}
			req["edits"] = map[string]string{"file.txt": tc.want}
			resp = call("create_merge_patch", req, 200)
		}
		got := call("get_file", map[string]any{"changes": []string{"LegacyBase", "LegacyEdit", resp["ipfsCID"].(string)}, "file_name": "file.txt"}, 200)
		if got["file"] != tc.want {
			t.Fatalf("%s merge: %v", tc.cid, got)
		}
	}

	merged := call("create_merge_patch", map[string]any{
		"changes": legacy, "source_changes": []string{"LegacyBase", "BranchPatch"},
		"commit_message": "Merge feature", "description": "Keep both branches' changes.",
	}, 200)["ipfsCID"].(string)
	mergeHistory := []string{"LegacyBase", "LegacyEdit", merged}
	for name, want := range map[string]string{"file.txt": "zero\none\ntwo\nthree\nfour\nFIVE", "branch.txt": "branch addition\n"} {
		result := call("get_file", map[string]any{"file_name": name, "changes": mergeHistory}, 200)
		if result["file"] != want {
			t.Fatalf("merge readback for %s: %v", name, result)
		}
	}

	repeated := call("create_merge_patch", map[string]any{
		"changes": mergeHistory, "source_changes": []string{"LegacyBase", "BranchPatch", "BranchNext"},
		"merge_base": []string{"LegacyBase", "BranchPatch"}, "commit_message": "Merge follow-up",
	}, 200)["ipfsCID"].(string)
	result = call("get_file", map[string]any{"file_name": "branch.txt", "changes": append(mergeHistory, repeated)}, 200)
	if result["file"] != "branch changed\n" {
		t.Fatalf("repeat merge did not use the approved source checkpoint: %v", result)
	}

	write(file, "zero\none\nnew line\nthree\nfour\nFIVE!\n")
	current := map[string]any{"name": "Legacy", "changes": legacy}
	message(call("save_changes", current, 200), project.Saved)
	message(call("save_changes", current, 200), project.NoChanges)
	my := call("get_my_changes", map[string]any{"name": "Legacy", "patches": legacy}, 200)
	if my["unSavedChanges"] != false || len(my["my_changes"].([]any)) != 1 {
		t.Fatalf("wrong draft state: %v", my)
	}
	change := my["my_changes"].([]any)[0]
	write(file, "extra local change")
	upload := map[string]any{"name": "Legacy", "change_name": change}
	if result := call("upload_changes", upload, 500); result["unsaved changes"] != float64(357) {
		t.Fatalf("upload accepted an unsaved workspace: %v", result)
	}
	write(file, "zero\none\nnew line\nthree\nfour\nFIVE!\n")
	upload["keep_visible"] = true
	cid := call("upload_changes", upload, 200)["ipfsCID"].(string)
	my = call("get_my_changes", map[string]any{"name": "Legacy", "patches": legacy}, 200)
	if len(my["my_changes"].([]any)) != 1 {
		t.Fatal("draft was hidden before its wallet transaction")
	}
	call("confirm_upload", upload, 200)
	my = call("get_my_changes", map[string]any{"name": "Legacy", "patches": legacy}, 200)
	if len(my["my_changes"].([]any)) != 0 {
		t.Fatal("confirmed draft is still visible")
	}
	accepted := []string{"LegacyBase", "LegacyEdit", cid}
	call("accept_change", map[string]any{"name": "Legacy", "patch": cid}, 200)
	message(call("check-project", map[string]any{"name": "Legacy", "changes": accepted}, 200), project.Current)
	if got := call("get_file", map[string]any{"file_name": "file.txt", "changes": accepted}, 200)["file"]; got != string(read(file)) {
		t.Fatalf("new patch replayed to %q", got)
	}

	write(file, "keep my newer local changes")
	conflictRequest := map[string]any{"name": "Legacy", "changes": legacy}
	result = call("search_conflicts", conflictRequest, 200)
	message(result, project.Outdated)
	files := result["conflicts"].(map[string]any)["files"].(map[string]any)
	if files[""].([]any)[0] != "file.txt" {
		t.Fatalf("missing conflict: %v", result)
	}
	call("update_project", conflictRequest, 500)
	if string(read(file)) != "keep my newer local changes" {
		t.Fatal("failed update changed the workspace")
	}
	conflictRequest["conflicts"] = map[string]any{"files": map[string]any{"": []map[string]any{{"filename": "file.txt", "action": 3}}}}
	message(call("update_project", conflictRequest, 200), project.Updated)
	if string(read(file)) != "keep my newer local changes" {
		t.Fatal("keep-local resolution changed the workspace")
	}
	write(filepath.Join(workspace, "local-only.txt"), "do not overwrite")
	gitDir := filepath.Join(workspace, ".git")
	if err := os.Mkdir(gitDir, 0700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(gitDir, "config"), "workspace metadata")
	call("update_project", map[string]any{
		"name": "Legacy", "changes": accepted,
		"conflicts": map[string]any{"files": map[string]any{"": []map[string]any{{"filename": "file.txt", "action": 1}}}},
	}, 200)
	if got := string(read(file)); got != "zero\none\nnew line\nthree\nfour\nFIVE!\n" {
		t.Fatalf("incoming resolution wrote %q", got)
	}
	if string(read(filepath.Join(workspace, "local-only.txt"))) != "do not overwrite" ||
		string(read(filepath.Join(gitDir, "config"))) != "workspace metadata" {
		t.Fatal("update did not preserve unrelated local files")
	}
	call("delete_change", upload, 200)
	call("accept_remove", map[string]any{"name": "Legacy", "patch": cid}, 200)
	if got := string(read(file)); got != "zero\none\ntwo\nthree\nfour\nFIVE" {
		t.Fatalf("removal wrote %q", got)
	}

	local := filepath.Join(root, "new")
	if err := os.Mkdir(local, 0700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(local, "main.go"), "package main\n")
	created := call("upload", map[string]any{"name": "New", "path": local}, 200)["ipfsCID"]
	if created == "" || len(call("getLocalProjects", nil, 200)["projects"].([]any)) != 3 {
		t.Fatal("new project was not registered")
	}

	// A later worktree edit must remain unstaged while the selected bytes
	// are committed and proposed. Publishing must work with a dirty tree.
	first := filepath.Join(local, "main.go")
	second := filepath.Join(local, "notes.txt")
	write(first, "package staged\n")
	write(second, "local note\n")
	request := map[string]any{"name": "New"}
	snapshot := func() map[string]any {
		return call("worktree_status", request, 200)["status"].(map[string]any)
	}
	if got := len(snapshot()["unstaged"].([]any)); got != 2 {
		t.Fatalf("want 2 unstaged paths, got %d", got)
	}
	call("stage_changes", map[string]any{"name": "New", "paths": []string{"main.go"}}, 200)
	write(first, "package editedAgain\n")
	status := snapshot()
	if len(status["staged"].([]any)) != 1 || len(status["unstaged"].([]any)) != 2 {
		t.Fatalf("staging must preserve the captured version: %v", status)
	}
	commit := func(message string) string {
		return call("commit_changes", map[string]any{"name": "New", "commit_message": message}, 200)["commit"].(map[string]any)["id"].(string)
	}
	firstCommit := commit("Update main")
	call("stage_changes", map[string]any{"name": "New", "all": true}, 200)
	call("stage_changes", map[string]any{"name": "New", "paths": []string{"notes.txt"}, "unstage": true}, 200)
	secondCommit := commit("Update main again")
	if got := len(snapshot()["unstaged"].([]any)); got != 1 {
		t.Fatalf("want the note to remain unstaged, got %d paths", got)
	}
	call("stage_changes", map[string]any{"name": "New", "paths": []string{"notes.txt"}}, 200)
	amended := call("commit_changes", map[string]any{
		"name": "New", "amend": true, "description": "Includes the note.",
	}, 200)["commit"].(map[string]any)
	if amended["message"] != "Update main again" || len(snapshot()["commits"].([]any)) != 2 {
		t.Fatalf("amending should preserve the message and replace the last commit: %v", amended)
	}
	secondCommit = amended["id"].(string)
	chain := []string{created.(string)}
	publish := func(id string, status int) map[string]any {
		return call("publish_commit", map[string]any{"name": "New", "commit_id": id, "changes": chain}, status)
	}
	publish(secondCommit, 500)
	firstCID := publish(firstCommit, 200)["ipfsCID"].(string)
	call("confirm_commit", map[string]any{"name": "New", "commit_id": firstCommit, "patch": firstCID}, 200)
	chain = append(chain, firstCID)
	readRemote := func(name string) map[string]any {
		return call("get_file", map[string]any{"file_name": name, "changes": chain}, 200)
	}
	if got := readRemote("main.go")["file"]; got != "package staged\n" {
		t.Fatalf("first commit contained %q", got)
	}
	call("get_file", map[string]any{"file_name": "notes.txt", "changes": chain}, 500)
	call("accept_change", map[string]any{"name": "New", "patch": firstCID}, 200)
	if got := string(read(first)); got != "package editedAgain\n" {
		t.Fatalf("acceptance overwrote a subsequent local commit: %q", got)
	}
	secondCID := publish(secondCommit, 200)["ipfsCID"].(string)
	chain = append(chain, secondCID)
	info := call("get_patch_info", map[string]any{"patch": secondCID}, 200)["info"].(map[string]any)
	if info["title"] != "Update main again" || info["description"] != "Includes the note." {
		t.Fatalf("published metadata did not survive IPFS upload: %v", info)
	}
	if got := readRemote("main.go")["file"]; got != "package editedAgain\n" {
		t.Fatalf("second commit contained %q", got)
	}
	if got := readRemote("notes.txt")["file"]; got != "local note\n" {
		t.Fatalf("amended commit omitted staged content: %q", got)
	}
	if _, err := os.Stat(filepath.Join(local, ".patches", "branches", "New", "changes", secondCommit, "patch_json.json")); err != nil {
		t.Fatalf("commit missing from checkout metadata: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "state", "New", "changes")); !os.IsNotExist(err) {
		t.Fatalf("registry should contain no patches, got %v", err)
	}

	// A removed checkout should not stop creation from a new existing folder.
	missing := filepath.Join(root, "removed")
	stale := filepath.Join(root, "state", "Retry")
	if err := os.Mkdir(stale, 0700); err != nil {
		t.Fatal(err)
	}
	locator, err := json.Marshal(map[string]string{"path": missing})
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(stale, "checkout.json"), string(locator))
	bad := call("upload", map[string]any{"name": "Retry", "path": missing}, 500)
	if !strings.Contains(bad["error"].(string), "enter the path to an existing folder") {
		t.Fatalf("missing input folder should have an actionable error: %v", bad)
	}
	replacement := filepath.Join(root, "replacement")
	if err := os.Mkdir(replacement, 0700); err != nil {
		t.Fatal(err)
	}
	cidAfterRetry := call("upload", map[string]any{"name": "Retry", "path": replacement}, 200)["ipfsCID"]
	message(call("check-project", map[string]any{"name": "Retry", "changes": []any{cidAfterRetry}}, 200), project.Current)

	// Existing local records move on first access.
	legacyCheckout := filepath.Join(root, "migrated")
	legacyRegistry := filepath.Join(root, "state", "Migrated")
	if err := os.Mkdir(legacyCheckout, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(legacyRegistry, "changes", "patch-1700000000"), 0700); err != nil {
		t.Fatal(err)
	}
	legacyDetails, err := json.Marshal(map[string]any{"project-name": "Migrated", "project-path": legacyCheckout, "project-changes": chain})
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(legacyRegistry, "project_details.json"), string(legacyDetails))
	message(call("check-project", map[string]any{"name": "Migrated", "changes": chain}, 200), project.Current)
	if _, err := os.Stat(filepath.Join(legacyCheckout, ".patches", "changes", "patch-1700000000")); err != nil {
		t.Fatalf("legacy draft did not migrate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacyRegistry, "changes")); !os.IsNotExist(err) {
		t.Fatalf("legacy registry retained patch storage: %v", err)
	}

}

type handlerTransport struct{ http.Handler }

func (transport handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	transport.ServeHTTP(recorder, r)
	if r.Body != nil {
		_ = r.Body.Close()
	}
	return recorder.Result(), nil
}

type testKubo struct {
	mu       sync.Mutex
	objects  map[string]map[string][]byte
	useCIDv0 bool
}

func (k *testKubo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	k.mu.Lock()
	defer k.mu.Unlock()

	switch r.URL.Path {
	case "/api/v0/add":
		if r.URL.Query().Get("pin") != "true" || r.URL.Query().Get("cid-version") != "0" {
			http.Error(w, "missing UnixFS options", 400)
			return
		}
		parts, err := r.MultipartReader()
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		files := map[string][]byte{}
		digest := sha256.New()
		encoder := json.NewEncoder(w)
		for {
			part, err := parts.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			name, err := url.PathUnescape(part.FileName())
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			content, err := io.ReadAll(part)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			_, relative, isChild := strings.Cut(name, "/")
			if part.Header.Get("Content-Type") != "application/x-directory" && isChild {
				files[relative] = content
				digest.Write([]byte(relative))
				digest.Write(content)
				_ = encoder.Encode(map[string]string{"Hash": hash(content)})
			}
		}
		cid := hex.EncodeToString(digest.Sum(nil))
		if k.useCIDv0 {
			// The test double models Kubo's CIDv0 shape. It is not a CID encoder.
			const alphabet = "abcdefghijkmnopq"
			encoded := strings.Map(func(r rune) rune {
				return rune(alphabet[strings.IndexRune("0123456789abcdef", r)])
			}, cid[:44])
			cid = "Qm" + encoded
		}
		k.objects[cid] = files
		_ = encoder.Encode(map[string]string{"Hash": cid})
	case "/api/v0/cat", "/api/v0/ls":
		arg := strings.TrimPrefix(r.URL.Query().Get("arg"), "/ipfs/")
		cid, name, _ := strings.Cut(arg, "/")
		files, ok := k.objects[cid]
		if !ok {
			http.Error(w, "missing CID", 404)
			return
		}
		if r.URL.Path == "/api/v0/cat" {
			if content, ok := files[name]; ok {
				_, _ = w.Write(content)
			} else {
				http.Error(w, "missing payload", 404)
			}
			return
		}
		links := []map[string]string{}
		for file, content := range files {
			if name == "" && !strings.Contains(file, "/") {
				links = append(links, map[string]string{"Name": file, "Hash": hash(content)})
			} else if base, ok := strings.CutPrefix(file, name+"/"); ok {
				links = append(links, map[string]string{"Name": base, "Hash": hash(content)})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Objects": []any{map[string]any{"Links": links}}})
	default:
		http.NotFound(w, r)
	}
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
