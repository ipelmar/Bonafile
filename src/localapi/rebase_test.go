package localapi_test

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"time"

	"github.com/ipelmar/bonafile/src/localapi"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ipelmar/bonafile/src/project"
)

func editCommit(t *testing.T, s *project.Service, branch, work, path, text string) project.LocalCommit {
	t.Helper()
	must(t, os.WriteFile(filepath.Join(work, path), []byte(text), 0600))
	must(t, s.Stage(t.Context(), branch, nil, true, false))
	c, err := s.Commit(t.Context(), branch, text, "description", false)
	must(t, err)
	return c
}

func advanceBranch(t *testing.T, s *project.Service, branch, work, base, path, text string) []string {
	t.Helper()
	c := editCommit(t, s, branch, work, path, text)
	cid, err := s.PublishCommit(t.Context(), branch, c.ID, []string{base})
	must(t, err)
	changes := []string{base, cid}
	must(t, s.Update(t.Context(), branch, changes, project.Resolution{}))
	return changes
}

func TestRebaseConflict(t *testing.T) {
	for _, action := range []string{"abort", "skip", "manual", "ours", "theirs"} {
		t.Run(action, func(t *testing.T) {
			s, work, base := fixture(t)
			ctx := t.Context()
			_, err := s.CheckoutBranch(ctx, "demo", "demo@dev", []string{base})
			must(t, err)
			const path = "src/x.txt"
			upstream := advanceBranch(t, s, "demo@dev", work, base, path, "upstream")
			_, err = s.CheckoutBranch(ctx, "demo@dev", "demo", []string{base})
			must(t, err)
			c := editCommit(t, s, "demo", work, path, "local")
			run := func(q project.RebaseRequest) project.RebaseResult {
				t.Helper()
				res, err := s.Rebase(ctx, "demo", q)
				must(t, err)
				return res
			}
			q := project.RebaseRequest{Action: "preview", Onto: "demo", Accepted: upstream, Base: upstream}
			if len(run(q).Preview) != 1 {
				t.Fatal("expected preview")
			}
			file := filepath.Join(work, path)
			assertText(t, file, "local")
			q.Action = "start"
			run(q)
			paused := run(project.RebaseRequest{Action: "status"}).Progress
			if paused == nil || !slices.Equal(paused.Conflicts, []string{path}) {
				t.Fatalf("%+v", paused)
			}
			if err = s.Stage(ctx, "demo", nil, true, false); err == nil {
				t.Fatal("stage during rebase")
			}
			assertText(t, file, "upstream")
			if action == "manual" || action == "abort" {
				must(t, os.WriteFile(file, []byte("edited"), 0600))
			}
			next := project.RebaseRequest{Action: action}
			if action != "skip" && action != "abort" {
				next.Action = "continue"
				next.Choices = map[string]string{path: action}
			}
			outcome := run(next)
			if action == "abort" {
				_, backup, ok := strings.Cut(outcome.Message, "saved in ")
				if !ok {
					t.Fatal(outcome.Message)
				}
				assertText(t, filepath.Join(backup, "files", path), "edited")
			}
			assertText(t, file, map[string]string{"abort": "local", "skip": "upstream", "manual": "edited", "ours": "upstream", "theirs": "local"}[action])
			if action != "abort" {
				run(project.RebaseRequest{Action: "restore", Revision: 1})
			}
			assertText(t, file, "local")
			st, err := s.WorkStatus(ctx, "demo")
			must(t, err)
			if len(st.Commits) != 1 || st.Commits[0].ID != c.ID || st.Rebase != nil {
				t.Fatalf("%+v", st)
			}
		})
	}
}

func TestRebaseReview(t *testing.T) {
	s, work, base := fixture(t)
	ctx := t.Context()
	main := advanceBranch(t, s, "demo", work, base, "main.txt", "main")
	const branch = "demo@dev"
	_, err := s.CheckoutBranch(ctx, "demo", branch, []string{base})
	must(t, err)
	dev := advanceBranch(t, s, branch, work, base, "feature.txt", "feature")
	editCommit(t, s, branch, work, "private.txt", "private")
	q := project.RebaseRequest{Action: "start", Onto: "demo", Accepted: dev, Base: main}
	res, err := s.Rebase(ctx, branch, q)
	must(t, err)
	if res.Progress == nil || !res.Progress.Ready {
		t.Fatalf("%+v", res)
	}
	res, err = s.Rebase(ctx, branch, project.RebaseRequest{Action: "publish"})
	must(t, err)
	p := res.Proposal
	if p == nil || len(p.Rewritten) != 1 || !slices.Equal(p.Original, dev) {
		t.Fatalf("%+v", p)
	}
	info, err := s.PatchInfo(ctx, p.Rewritten[0])
	must(t, err)
	if info.Title != "feature" || info.Description != "description" {
		t.Fatalf("%+v", info)
	}
	q = project.RebaseRequest{Action: "continue", Accepted: dev}
	if _, err = s.Rebase(ctx, branch, q); err == nil {
		t.Fatal("continued before approval")
	}
	q.Accepted = slices.Concat(main, p.Rewritten)
	_, err = s.Rebase(ctx, branch, q)
	must(t, err)
	st, err := s.WorkStatus(ctx, branch)
	must(t, err)
	if len(st.Commits) != 1 || st.Commits[0].Message != "private" || st.Commits[0].CID != "" || !slices.Equal(st.Changes, q.Accepted) {
		t.Fatalf("%+v", st)
	}
	for _, name := range []string{"private", "main", "feature"} {
		assertText(t, filepath.Join(work, name+".txt"), name)
	}
}

func TestRebaseAfterSharedRewrite(t *testing.T) {
	s, work, base := fixture(t)
	ctx := t.Context()
	main := advanceBranch(t, s, "demo", work, base, "upstream", "new tip")
	const branch = "demo@dev"
	_, err := s.CheckoutBranch(ctx, "demo", branch, []string{base})
	must(t, err)
	advanceBranch(t, s, branch, work, base, "old", "replaced")
	editCommit(t, s, branch, work, "one", "first")
	editCommit(t, s, branch, work, "two", "second")
	q := project.RebaseRequest{Action: "start", Onto: branch, Accepted: main, Base: main}
	extra := filepath.Join(work, "extra")
	must(t, os.WriteFile(extra, []byte("unrelated"), 0600))
	if _, err = s.Rebase(ctx, branch, q); err == nil {
		t.Fatal("dirty rebase")
	}
	must(t, s.Stage(ctx, branch, nil, true, false))
	if _, err = s.Rebase(ctx, branch, q); err == nil {
		t.Fatal("staged rebase")
	}
	must(t, s.Stage(ctx, branch, nil, true, true))
	must(t, os.Remove(extra))
	_, err = s.Rebase(ctx, branch, q)
	must(t, err)
	if _, err = os.Stat(filepath.Join(work, "old")); !os.IsNotExist(err) {
		t.Fatal("resurrected obsolete accepted file")
	}
	assertText(t, filepath.Join(work, "upstream"), "new tip")
	assertText(t, filepath.Join(work, "one"), "first")
	assertText(t, filepath.Join(work, "two"), "second")
	st, err := s.WorkStatus(ctx, branch)
	must(t, err)
	if len(st.Commits) != 2 || st.Commits[0].Message != "first" || st.Commits[1].Message != "second" {
		t.Fatalf("%+v", st)
	}
}

func TestFastForwardRebaseAPI(t *testing.T) {
	s, work, base := fixture(t)
	main := advanceBranch(t, s, "demo", work, base, "upstream", "new tip")
	const branch = "demo@dev"
	_, err := s.CheckoutBranch(t.Context(), "demo", branch, []string{base})
	must(t, err)
	api := localapi.New(s, nil, 10*time.Second)
	call := func(action string) project.RebaseResult {
		t.Helper()
		body, err := json.Marshal(map[string]any{"name": branch, "rebase_action": action, "source_branch": "demo", "changes": []string{base}, "source_changes": main})
		must(t, err)
		request := httptest.NewRequest("POST", "http://127.0.0.1:8000/api/rebase", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, request)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		var response struct{ Result project.RebaseResult }
		must(t, json.Unmarshal(w.Body.Bytes(), &response))
		return response.Result
	}
	if !call("preview").CanStart {
		t.Fatal("preview must allow fast forward")
	}
	if !call("start").Progress.Ready {
		t.Fatal("review required")
	}
	assertText(t, filepath.Join(work, "upstream"), "new tip")
	if p := call("publish").Proposal; p == nil || len(p.Rewritten) != 0 {
		t.Fatalf("%+v", p)
	}
	call("abort")
	if _, err = os.Stat(filepath.Join(work, "upstream")); !os.IsNotExist(err) {
		t.Fatal("abort failed")
	}
}
