package project

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ipelmar/bonafile/src/patch"
	"github.com/ipelmar/bonafile/src/storage"
	"github.com/ipfs/go-cid"
	"golang.org/x/crypto/argon2"
)

const (
	privatePrefix   = "private-"
	privateMarker   = "bonafile-private-v1"
	privateSaltSize = 16
	privateKeySize  = 32
	maxPrivateFile  = 256 << 20
)

type privateContextKey struct{}

type privateKey struct {
	salt [privateSaltSize]byte
	key  [privateKeySize]byte
}

func WithPrivateKey(ctx context.Context, encoded string) (context.Context, error) {
	if encoded == "" {
		return ctx, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) != privateSaltSize+privateKeySize {
		return ctx, errors.New("invalid private project key")
	}
	var key privateKey
	copy(key.salt[:], raw[:privateSaltSize])
	copy(key.key[:], raw[privateSaltSize:])
	return context.WithValue(ctx, privateContextKey{}, key), nil
}

func (k privateKey) token() string {
	return base64.RawURLEncoding.EncodeToString(append(k.salt[:], k.key[:]...))
}

func privateKeyFrom(ctx context.Context) (privateKey, bool) {
	key, ok := ctx.Value(privateContextKey{}).(privateKey)
	return key, ok
}

func IsPrivate(name string) bool {
	root, _, _ := strings.Cut(name, "@")
	identifier, ok := strings.CutPrefix(root, privatePrefix)
	if !ok {
		return false
	}
	if _, err := cid.Decode(identifier); err == nil {
		return true
	}
	// Retain existing private project classification for legacy names.
	return len(identifier) == 46 && strings.HasPrefix(identifier, "Qm") &&
		!strings.ContainsFunc(identifier, func(c rune) bool {
			return !strings.ContainsRune("123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz", c)
		})
}

func derivePrivateKey(password string, salt [privateSaltSize]byte) privateKey {
	key := privateKey{salt: salt}
	copy(key.key[:], argon2.IDKey([]byte(password), salt[:], 3, 64*1024, 2, privateKeySize))
	return key
}

func (k privateKey) cipher() (cipher.AEAD, error) {
	hash := hmac.New(sha256.New, k.key[:])
	hash.Write([]byte("bonafile-private-encryption-v1"))
	block, err := aes.NewCipher(hash.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (k privateKey) filename(name string) string {
	hash := hmac.New(sha256.New, k.key[:])
	hash.Write([]byte("bonafile-private-path-v1\x00" + name))
	return hex.EncodeToString(hash.Sum(nil))
}

func (k privateKey) writeDirectory(ctx context.Context, src, dst string) error {
	aead, err := k.cipher()
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dst, privateMarker), k.salt[:], 0600); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > maxPrivateFile {
			return errors.New("private patch files must be regular files of at most 256 MiB")
		}
		name, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		content, err := io.ReadAll(io.LimitReader(file, maxPrivateFile+1))
		closeErr := file.Close()
		if err := errors.Join(err, closeErr); err != nil {
			return err
		}
		if len(content) > maxPrivateFile {
			return errors.New("private patch file exceeds 256 MiB")
		}
		sealed := aead.Seal(nil, nil, content, []byte(name))
		return os.WriteFile(filepath.Join(dst, k.filename(name)), sealed, 0600)
	})
}

// privateStore presents encrypted IPFS objects through the ordinary patch reader.
type privateStore struct{ Storage }

func (s privateStore) CatPath(ctx context.Context, cid, name string, dest io.Writer) error {
	key, unlocked := privateKeyFrom(ctx)
	if !unlocked {
		return s.Storage.CatPath(ctx, cid, name, dest)
	}
	aead, err := key.cipher()
	if err != nil {
		return err
	}
	data, err := patch.Read(ctx, s.Storage, cid, key.filename(name), maxPrivateFile+aead.Overhead())
	if err != nil {
		return err
	}
	plaintext, err := aead.Open(nil, nil, data, []byte(name))
	if err != nil {
		return errors.New("could not authenticate private project data")
	}
	_, err = dest.Write(plaintext)
	return err
}

func (s privateStore) Links(ctx context.Context, cid, name string) (map[string]string, error) {
	root, err := s.Storage.Links(ctx, cid, ".")
	if err != nil {
		return nil, err
	}
	if _, encrypted := root[privateMarker]; !encrypted {
		if name == "." {
			return root, nil
		}
		return s.Storage.Links(ctx, cid, name)
	}
	if name == "." {
		key, ok := privateKeyFrom(ctx)
		if !ok {
			return nil, errors.New("unlock the private project first")
		}
		return map[string]string{"proposal.json": root[key.filename("proposal.json")]}, nil
	}
	return nil, errors.New("private files must be read through Bonafile")
}

func (s *Service) writePrivate(ctx context.Context, dir string, key privateKey) (string, error) {
	encrypted, err := os.MkdirTemp(s.dir, ".private-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(encrypted)
	if err := key.writeDirectory(ctx, dir, encrypted); err != nil {
		return "", err
	}
	return s.store.AddDirectory(ctx, encrypted)
}

func (s *Service) publishPatch(ctx context.Context, dir, name string, history []string) (string, error) {
	encrypted := IsPrivate(name)
	if len(history) != 0 {
		ctx = storage.WithHistoryBackend(ctx, history)
		store := s.store
		links, err := store.Storage.Links(ctx, history[0], ".")
		if err != nil {
			return "", err
		}
		_, encryptedBase := links[privateMarker]
		if encrypted && !encryptedBase {
			return "", errors.New("private project has an unencrypted base")
		}
		encrypted = encryptedBase
	}
	if !encrypted {
		return s.store.AddDirectory(ctx, dir)
	}
	key, ok := privateKeyFrom(ctx)
	if !ok {
		return "", errors.New("unlock the private project before publishing")
	}
	// Authenticate against the existing history before using this key to publish.
	if len(history) != 0 {
		if _, err := patch.Read(ctx, s.store, history[0], "patch_json.json", 16<<20); err != nil {
			return "", fmt.Errorf("verify private project password: %w", err)
		}
	}
	return s.writePrivate(ctx, dir, key)
}
