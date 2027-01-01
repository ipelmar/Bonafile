package patch

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
)

const maxIgnoreFileBytes = 1 << 20

// Git ignore rules are scoped to their containing directory.
const ignoreFileName = ".gitignore"

type ignoreScope struct {
	patterns []gitignore.Pattern
	blocked  bool
}

type ignoreWalker struct {
	root    *os.Root
	scopes  map[string]ignoreScope
	tracked map[string]bool
}

func newIgnoreWalker(root *os.Root, trees []Tree) *ignoreWalker {
	w := &ignoreWalker{root: root, scopes: make(map[string]ignoreScope), tracked: make(map[string]bool)}
	for _, tree := range trees {
		for name := range tree.Files {
			w.track(name)
		}
		for name := range tree.Folders {
			w.track(name)
		}
	}
	return w
}

func (w *ignoreWalker) track(name string) {
	for name != "." {
		w.tracked[name] = true
		name = path.Dir(name)
	}
}

// enter loads rules lazily, so ignored dependency trees are never traversed.
func (w *ignoreWalker) enter(dir string, parent ignoreScope, blocked bool) error {
	scope := ignoreScope{patterns: parent.patterns, blocked: blocked}
	if !blocked {
		scope.patterns = append([]gitignore.Pattern(nil), parent.patterns...)
		patterns, err := readIgnoreFile(w.root, dir, ignoreFileName)
		if err != nil {
			return err
		}
		scope.patterns = append(scope.patterns, patterns...)
	}
	w.scopes[dir] = scope
	return nil
}

func readIgnoreFile(root *os.Root, dir, file string) ([]gitignore.Pattern, error) {
	name := path.Join(dir, file)
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Never follow a symlink for ignore rules, including one within the checkout.
	if !info.Mode().IsRegular() {
		return nil, nil
	}
	if info.Size() > maxIgnoreFileBytes {
		return nil, fmt.Errorf("ignore file %q exceeds %d bytes", name, maxIgnoreFileBytes)
	}
	fileHandle, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer fileHandle.Close()
	data, err := io.ReadAll(io.LimitReader(fileHandle, maxIgnoreFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxIgnoreFileBytes {
		return nil, fmt.Errorf("ignore file %q exceeds %d bytes", name, maxIgnoreFileBytes)
	}
	var domain []string
	if dir != "." {
		domain = strings.Split(dir, "/")
	}
	var patterns []gitignore.Pattern
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	scanner.Buffer(make([]byte, 4096), maxIgnoreFileBytes+1)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, gitignore.ParsePattern(line, domain))
	}
	return patterns, scanner.Err()
}

func (w *ignoreWalker) exclude(name string, isDir bool) (bool, error) {
	parent := w.scopes[path.Dir(name)]
	ignored := parent.blocked || gitignore.NewMatcher(parent.patterns).Match(strings.Split(name, "/"), isDir)
	if ignored && !w.tracked[name] {
		return true, nil
	}
	if isDir {
		// Traverse excluded directories only for already tracked descendants.
		// Negations cannot re-include an untracked child of an excluded parent.
		return false, w.enter(name, parent, ignored)
	}
	return false, nil
}
