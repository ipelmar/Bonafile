package project

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/ipelmar/bonafile/src/patch"
	"github.com/ipelmar/bonafile/src/storage"
)

func (s *Service) CreatePrivate(ctx context.Context, label, workspace, password string) (name, cid string, err error) {
	if len(password) < 12 || len(password) > 1024 {
		return "", "", errors.New("use a project password of 12 to 1024 bytes")
	}
	workspace, err = s.resolveWorkspace(workspace)
	if err != nil {
		return "", "", err
	}
	if existing, headErr := checkoutBranchName(filepath.Join(workspace, ".patches")); headErr == nil && IsPrivate(existing) && !strings.Contains(existing, "@") {
		_, existingLabel, err := s.UnlockPrivate(ctx, existing, password)
		if err != nil || existingLabel != label {
			return "", "", errors.New("this folder already contains a different private project")
		}
		if err := s.AttachCheckout(existing, workspace); err != nil {
			return "", "", err
		}
		dir, unlock, err := s.project(existing)
		if err != nil {
			return "", "", err
		}
		defer unlock()
		state, err := readDetails(dir)
		if err != nil {
			return "", "", err
		}
		if len(state.Changes) == 1 && storage.HasBackendSelection(ctx) && storage.BackendForCID(state.Changes[0]) != storage.SelectedBackend(ctx) {
			return "", "", errors.New("this checkout already uses a different storage backend")
		}
		if len(state.Changes) != 1 {
			return "", "", errors.New("this private project already has history")
		}
		return existing, state.Changes[0], nil
	}
	var salt [privateSaltSize]byte
	rand.Read(salt[:])
	key := derivePrivateKey(password, salt)
	ctx = context.WithValue(ctx, privateContextKey{}, key)
	name, err = s.PrivateLabel(ctx, label, true)
	if err != nil {
		return "", "", err
	}
	cid, err = s.Create(ctx, name, workspace)
	return name, cid, err
}

func (s *Service) PrivateLabel(ctx context.Context, label string, repository bool) (string, error) {
	key, ok := privateKeyFrom(ctx)
	if !ok {
		return "", errors.New("unlock the private project first")
	}
	if strings.TrimSpace(label) != label || label == "" || len(label) > 60 || strings.Contains(label, "@") || (!repository && label == "main") {
		return "", errors.New("enter a name of up to 60 bytes without @. The branch name main is reserved")
	}
	dir, err := os.MkdirTemp(s.dir, ".label-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "label"), []byte(label), 0600); err != nil {
		return "", err
	}
	cid, err := s.writePrivate(ctx, dir, key)
	if err != nil {
		return "", err
	}
	if repository {
		return privatePrefix + cid, nil
	}
	return cid, nil
}

func (s *Service) UnlockPrivate(ctx context.Context, name, password string) (string, string, error) {
	if !IsPrivate(name) || len(password) == 0 || len(password) > 1024 {
		return "", "", errors.New("enter a valid private project ID and password")
	}
	root, _, _ := strings.Cut(name, "@")
	raw, err := patch.Read(ctx, s.store.Storage, strings.TrimPrefix(root, privatePrefix), privateMarker, privateSaltSize)
	if err != nil {
		return "", "", err
	}
	if len(raw) != privateSaltSize {
		return "", "", errors.New("invalid private project format")
	}
	key := derivePrivateKey(password, [privateSaltSize]byte(raw))
	ctx = context.WithValue(ctx, privateContextKey{}, key)
	label, err := s.ReadPrivateLabel(ctx, name)
	if err != nil {
		return "", "", errors.New("could not unlock the private project. Check the password and try again")
	}
	return key.token(), label, nil
}

func (s *Service) ReadPrivateLabel(ctx context.Context, name string) (string, error) {
	if !IsPrivate(name) {
		return name, nil
	}
	root, branch, _ := strings.Cut(name, "@")
	id := strings.TrimPrefix(root, privatePrefix)
	if branch != "" {
		id = branch
	}
	key, ok := privateKeyFrom(ctx)
	if !ok {
		return "", errors.New("unlock the private project first")
	}
	// Read the ciphertext directly so a plain IPFS object cannot masquerade as
	// a successful password check.
	aead, err := key.cipher()
	if err != nil {
		return "", err
	}
	raw, err := patch.Read(ctx, s.store.Storage, id, key.filename("label"), 60+aead.Overhead())
	if err != nil {
		return "", err
	}
	label, err := aead.Open(nil, nil, raw, []byte("label"))
	return string(label), err
}
