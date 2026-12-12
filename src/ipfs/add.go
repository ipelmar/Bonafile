package ipfs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
)

// Add streams a file to Kubo and pins it locally. The caller owns source.
func (k *Kubo) Add(ctx context.Context, name string, source io.Reader) (string, error) {
	return k.add(ctx, func(form *multipart.Writer) error {
		part, err := form.CreateFormFile("file", url.PathEscape(name))
		if err != nil {
			return err
		}
		_, err = io.Copy(part, source)
		return err
	})
}

// AddDirectory uploads a UnixFS tree and returns the CID of its root directory.
func (k *Kubo) AddDirectory(ctx context.Context, directory string) (string, error) {
	return k.add(ctx, func(form *multipart.Writer) error {
		return filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			relative, err := filepath.Rel(filepath.Dir(directory), path)
			if err != nil {
				return err
			}
			name := url.PathEscape(filepath.ToSlash(relative))
			if entry.IsDir() {
				headers := make(textproto.MIMEHeader)
				headers.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, name))
				headers.Set("Content-Type", "application/x-directory")
				_, err := form.CreatePart(headers)
				return err
			}
			if !entry.Type().IsRegular() {
				return fmt.Errorf("cannot upload special file %q", path)
			}
			part, err := form.CreateFormFile("file", name)
			if err != nil {
				return err
			}
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(part, file)
			closeErr := file.Close()
			return errors.Join(copyErr, closeErr)
		})
	})
}

// AddWebDirectory uploads a static site as a directory whose root contains
// index.html, so the returned CID can be opened directly by an IPFS gateway.
func (k *Kubo) AddWebDirectory(ctx context.Context, directory string) (string, error) {
	info, err := os.Stat(directory)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("web build path %q is not a directory", directory)
	}
	if _, err := os.Stat(filepath.Join(directory, "index.html")); err != nil {
		return "", fmt.Errorf("web build %q has no index.html: %w", directory, err)
	}
	return k.addWithOptions(ctx, true, false, func(form *multipart.Writer) error {
		return filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if path == directory {
				return nil
			}
			relative, err := filepath.Rel(directory, path)
			if err != nil {
				return err
			}
			name := url.PathEscape(filepath.ToSlash(relative))
			if entry.IsDir() {
				headers := make(textproto.MIMEHeader)
				headers.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, name))
				headers.Set("Content-Type", "application/x-directory")
				_, err := form.CreatePart(headers)
				return err
			}
			if !entry.Type().IsRegular() {
				return fmt.Errorf("cannot upload special file %q", path)
			}
			part, err := form.CreateFormFile("file", name)
			if err != nil {
				return err
			}
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(part, file)
			closeErr := file.Close()
			return errors.Join(copyErr, closeErr)
		})
	})
}

func (k *Kubo) add(ctx context.Context, write func(*multipart.Writer) error) (string, error) {
	return k.addWithOptions(ctx, false, true, write)
}

func (k *Kubo) addWithOptions(ctx context.Context, wrapWithDirectory, pin bool, write func(*multipart.Writer) error) (string, error) {
	reader, writer := io.Pipe()
	defer reader.Close()
	form := multipart.NewWriter(writer)
	contentType := form.FormDataContentType()
	go func() {
		err := write(form)
		if err == nil {
			err = form.Close()
		}
		writer.CloseWithError(err)
	}()

	args := url.Values{
		"pin": {strconv.FormatBool(pin)}, "cid-version": {"0"}, "raw-leaves": {"false"},
		"hash": {"sha2-256"}, "progress": {"false"},
	}
	if wrapWithDirectory {
		args.Set("cid-version", "1")
		args.Set("wrap-with-directory", "true")
		args.Set("recursive", "true")
	}
	resp, err := k.request(ctx, "add", args, reader, contentType)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	decoder := json.NewDecoder(resp.Body)
	var hash string
	for {
		var result struct{ Hash string }
		err := decoder.Decode(&result)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("decode Kubo add response: %w", err)
		}
		if !validCIDToken(result.Hash) {
			return "", errors.New("Kubo returned an invalid content identifier")
		}
		hash = result.Hash
	}
	if failure := resp.Trailer.Get("X-Stream-Error"); failure != "" {
		return "", fmt.Errorf("Kubo add: %s", failure)
	}
	if hash == "" {
		return "", errors.New("Kubo returned no content identifier")
	}
	return hash, nil
}
