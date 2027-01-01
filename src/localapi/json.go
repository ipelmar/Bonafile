package localapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/src/project"
)

type cidList []string

func (l *cidList) UnmarshalJSON(input []byte) error {
	var items []json.RawMessage
	if err := json.Unmarshal(input, &items); err != nil {
		return err
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		var cid string
		if len(item) > 0 && item[0] == '{' {
			var object struct{ CID string }
			if err := json.Unmarshal(item, &object); err != nil {
				return err
			}
			cid = object.CID
		} else if err := json.Unmarshal(item, &cid); err != nil {
			return err
		}
		if cid == "" || strings.ContainsFunc(cid, func(c rune) bool {
			return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9')
		}) {
			return errors.New("invalid patch CID")
		}
		values = append(values, cid)
	}
	*l = values
	return nil
}

type input struct {
	RecoverInterruptedUpdates *bool              `json:"recoverInterruptedUpdates"`
	StorageBackend            string             `json:"storage_backend"`
	InspectConflicts          bool               `json:"inspect_conflicts"`
	Edits                     map[string]string  `json:"edits"`
	Providers                 bool               `json:"providers"`
	Password                  string             `json:"password"`
	Private                   bool               `json:"private"`
	Repository                bool               `json:"repository"`
	RebaseAction              string             `json:"rebase_action"`
	Choices                   map[string]string  `json:"choices"`
	Revision                  int                `json:"revision"`
	Name                      string             `json:"name"`
	CurrentName               string             `json:"current_name"`
	Path                      string             `json:"path"`
	FileName                  string             `json:"file_name"`
	ChangeName                string             `json:"change_name"`
	Changes                   cidList            `json:"changes"`
	MergeBase                 cidList            `json:"merge_base"`
	SourceHash                string             `json:"source_hash"`
	SourceBranch              string             `json:"source_branch"`
	TargetHash                string             `json:"target_hash"`
	SourceChanges             cidList            `json:"source_changes"`
	Patches                   cidList            `json:"patches"`
	Patch                     string             `json:"patch"`
	KeepVisible               bool               `json:"keep_visible"`
	Paths                     []string           `json:"paths"`
	All                       bool               `json:"all"`
	Unstage                   bool               `json:"unstage"`
	Staged                    bool               `json:"staged"`
	Amend                     bool               `json:"amend"`
	CommitID                  string             `json:"commit_id"`
	Index                     int                `json:"index"`
	Description               string             `json:"description"`
	CommitMessage             string             `json:"commit_message"`
	Conflicts                 project.Resolution `json:"conflicts"`
}

type response map[string]any
type action func(*http.Request, input) (response, error)

func message(value any, err error) (response, error) {
	return response{"message": value}, err
}

func decodeInput(w http.ResponseWriter, r *http.Request) (input, bool) {
	var in input
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, response{"error": "expected application/json"})
		return input{}, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err == nil {
		trimmed := bytes.TrimSpace(body)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			err = errors.New("expected a JSON object")
		} else {
			err = json.Unmarshal(trimmed, &in)
		}
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, response{"error": err.Error()})
		return input{}, false
	}
	return in, true
}

func handler(do action, timeout time.Duration, onSuccess func(input)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in input
		if r.Method == http.MethodPost {
			var ok bool
			in, ok = decodeInput(w, r)
			if !ok {
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		result, err := do(r.WithContext(ctx), in)
		if errors.Is(err, project.ErrUnsaved) {
			writeJSON(w, http.StatusInternalServerError, response{"unsaved changes": 357})
		} else if err != nil {
			writeJSON(w, http.StatusInternalServerError, response{"error": err.Error()})
		} else {
			writeJSON(w, http.StatusOK, result)
			if onSuccess != nil {
				onSuccess(in)
			}
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, result response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(result)
}
