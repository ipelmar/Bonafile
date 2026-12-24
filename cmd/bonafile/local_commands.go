package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/ipelmar/bonafile/src/chain"
	"github.com/ipelmar/bonafile/src/project"
)

// Resolve shell arguments against the invocation directory. The project API
// uses checkout-relative paths even when the command runs in a subdirectory.
func checkoutPaths(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, nil
	}
	_, root, err := currentProject()
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "" {
			return nil, errors.New("empty path; specify a file or folder")
		}
		absolute, err := filepath.Abs(arg)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, absolute)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("%q is outside this checkout", arg)
		}
		paths = append(paths, filepath.ToSlash(rel))
	}
	return paths, nil
}

func runDiff(ctx context.Context, service *project.Service, args []string, rpcEndpoint string, client *http.Client, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("bonafile diff", flag.ContinueOnError)
	flags.SetOutput(stderr)
	staged := flags.Bool("staged", false, "show staged changes")
	commitCID := flags.String("commit", "", "show an accepted commit's diff against its first parent")
	if err := flags.Parse(args); err != nil {
		return err
	}
	name, err := attachCurrentCheckout(service)
	if err != nil {
		return err
	}
	paths, err := checkoutPaths(flags.Args())
	if err != nil {
		return err
	}
	var diffs []project.FileDiff
	if *commitCID != "" {
		if *staged {
			return errors.New("--staged cannot be combined with --commit")
		}
		manifest, err := deploymentManifest()
		if err != nil {
			return err
		}
		history, err := chain.AcceptedChanges(ctx, manifest, rpcEndpoint, name, client)
		if err != nil {
			return err
		}
		index := project.HistoryCommitIndex(history, *commitCID)
		if index < 0 {
			return fmt.Errorf("commit %q is not in the accepted history for %s", *commitCID, name)
		}
		diffs, err = service.HistoryDiff(ctx, history, index)
		if err != nil {
			return err
		}
	} else {
		diffs, err = service.Diff(ctx, name, *staged)
		if err != nil {
			return err
		}
	}
	if len(paths) > 0 {
		selected := diffs[:0]
		for _, diff := range diffs {
			for _, path := range paths {
				if path == "." || path == diff.Path || strings.HasPrefix(diff.Path, strings.TrimSuffix(path, "/")+"/") {
					selected = append(selected, diff)
					break
				}
			}
		}
		diffs = selected
	}
	if len(diffs) == 0 {
		_, err := fmt.Fprintln(stdout, styleFor(stdout).muted("No changes"))
		return err
	}
	for index, diff := range diffs {
		if index > 0 {
			if _, err := fmt.Fprintln(stdout); err != nil {
				return err
			}
		}
		if err := project.FormatDiff(stdout, diff); err != nil {
			return err
		}
	}
	return nil
}

func runBlame(ctx context.Context, service *project.Service, args []string, rpcEndpoint string, client *http.Client, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: bonafile blame <file>")
	}
	name, err := attachCurrentCheckout(service)
	if err != nil {
		return err
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	history, err := chain.AcceptedChanges(ctx, manifest, rpcEndpoint, name, client)
	if err != nil {
		return err
	}
	paths, err := checkoutPaths(args)
	if err != nil {
		return err
	}
	lines, err := service.HistoryBlame(ctx, history, paths[0])
	if err != nil {
		return err
	}
	style := styleFor(stdout)
	type commitCredit struct{ author, title string }
	authors := make(map[string]commitCredit)
	for _, line := range lines {
		if _, ok := authors[line.CID]; ok {
			continue
		}
		author, err := chain.ChangeMaker(ctx, manifest, rpcEndpoint, name, line.CID, client)
		if err != nil {
			author = "unknown"
		}
		info, _ := service.PatchInfo(ctx, line.CID)
		authors[line.CID] = commitCredit{author: author, title: info.Title}
	}
	for _, line := range lines {
		credit := authors[line.CID]
		author := credit.author
		if len(author) > 13 {
			author = author[:8] + "…" + author[len(author)-4:]
		}
		title := credit.title
		if title == "" {
			title = line.CID
		}
		if len(title) > 24 {
			title = title[:21] + "…"
		}
		if _, err := fmt.Fprintf(stdout, "%s %s %s %s\n", style.muted(fmt.Sprintf("%4d", line.Number)), style.hash(author), style.muted(title), line.Text); err != nil {
			return err
		}
	}
	return nil
}

func runRestore(ctx context.Context, service *project.Service, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("bonafile restore", flag.ContinueOnError)
	flags.SetOutput(stderr)
	all := flags.Bool("all", false, "restore all matching changes")
	staged := flags.Bool("staged", false, "remove changes from the staging index")
	discard := flags.Bool("discard", false, "confirm discarding unstaged worktree changes")
	if err := flags.Parse(args); err != nil {
		return err
	}
	paths := flags.Args()
	if *all && len(paths) != 0 {
		return errors.New("use either --all or explicit paths, not both")
	}
	if !*all && len(paths) == 0 {
		return errors.New("usage: bonafile restore [--staged] [--all | paths…]")
	}
	if *staged && *discard {
		return errors.New("choose either --staged to unstage or --discard to discard edits")
	}
	if !*staged && !*discard {
		return errors.New("restoring worktree files discards edits; add --discard to confirm")
	}
	name, err := attachCurrentCheckout(service)
	if err != nil {
		return err
	}
	paths, err = checkoutPaths(paths)
	if err != nil {
		return err
	}
	recovery, err := service.RestoreWithBackup(ctx, name, paths, *all, *staged)
	if err != nil {
		return err
	}
	if recovery != "" {
		fmt.Fprintf(stdout, "Previous files saved in %s\n", recovery)
	}
	verb := "Restored worktree"
	if *staged {
		verb = "Unstaged"
	}
	_, err = fmt.Fprintf(stdout, "%s changes in %s\n", styleFor(stdout).success(verb), styleFor(stdout).brand(name))
	return err
}

func runUpdate(ctx context.Context, service *project.Service, args []string, rpcEndpoint string, client *http.Client, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("bonafile update", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var ours, theirs, deletePaths stringListFlag
	flags.Var(&ours, "ours", "keep the local version of a conflicting path (repeatable)")
	flags.Var(&theirs, "theirs", "use the accepted incoming version of a conflicting path (repeatable)")
	flags.Var(&deletePaths, "delete", "delete a conflicting path (repeatable)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if len(flags.Args()) != 0 {
		return errors.New("update uses the current checkout and takes no positional arguments")
	}
	name, err := attachCurrentCheckout(service)
	if err != nil {
		return err
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	accepted, err := chain.AcceptedChanges(ctx, manifest, rpcEndpoint, name, client)
	if err != nil {
		return err
	}
	_, conflicts, err := service.Conflicts(ctx, name, accepted)
	if err != nil {
		return err
	}
	selected := map[string]int{}
	for _, path := range ours {
		selected[filepath.ToSlash(filepath.Clean(path))] = project.ResolutionKeepLocal
	}
	for _, path := range theirs {
		selected[filepath.ToSlash(filepath.Clean(path))] = project.ResolutionUseIncoming
	}
	for _, path := range deletePaths {
		selected[filepath.ToSlash(filepath.Clean(path))] = project.ResolutionDelete
	}
	valid := map[string]bool{}
	for _, folder := range conflicts.Folders {
		valid[folder] = true
	}
	for directory, files := range conflicts.Files {
		for _, file := range files {
			path := file
			if directory != "" {
				path = directory + "/" + file
			}
			valid[path] = true
		}
	}
	resolution := project.Resolution{Folders: []project.FolderResolution{}, Files: map[string][]project.FileResolution{}}
	for name := range selected {
		if !valid[name] {
			return fmt.Errorf("%q is not a reported update conflict", name)
		}
	}
	for _, folder := range conflicts.Folders {
		action, ok := selected[folder]
		if !ok {
			return fmt.Errorf("update conflict in %q; resolve with --ours, --theirs, or --delete", folder)
		}
		resolution.Folders = append(resolution.Folders, project.FolderResolution{Name: folder, Action: action})
	}
	for directory, files := range conflicts.Files {
		for _, file := range files {
			path := file
			if directory != "" {
				path = directory + "/" + file
			}
			action, ok := selected[path]
			if !ok {
				return fmt.Errorf("update conflict in %q; resolve with --ours, --theirs, or --delete", path)
			}
			resolution.Files[directory] = append(resolution.Files[directory], project.FileResolution{Name: file, Action: action})
		}
	}
	if err := service.Update(ctx, name, accepted, resolution); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "%s %s\n", styleFor(stdout).success("Updated"), styleFor(stdout).brand(name))
	return err
}

func runCreate(ctx context.Context, service *project.Service, args []string, rpcEndpoint, from string, signer *chain.TransactionSigner, client *http.Client, stdout io.Writer, seed func(string) error) error {
	private := len(args) != 0 && args[0] == "--private"
	if private {
		args = args[1:]
	}
	if len(args) < 1 || len(args) > 2 {
		return errors.New("usage: bonafile create [--private] <project-name> [existing-folder]")
	}
	folder := "."
	if len(args) == 2 {
		folder = args[1]
	}
	folder, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	name := args[0]
	var cid string
	if private {
		password, passwordErr := privatePassword()
		if passwordErr != nil {
			return passwordErr
		}
		name, cid, err = service.CreatePrivate(ctx, name, folder, password)
	} else {
		cid, err = service.Create(ctx, name, folder)
	}
	if err != nil {
		return err
	}
	tx, err := chain.CreateProject(ctx, manifest, rpcEndpoint, from, cid, name, signer, client)
	if err != nil {
		return fmt.Errorf("base snapshot is stored locally, but project creation was not submitted: %w", err)
	}
	if err := chain.WaitForTransaction(ctx, manifest, rpcEndpoint, tx, client); err != nil {
		return fmt.Errorf("project creation transaction %s: %w", tx, err)
	}
	if err := seed(name); err != nil {
		fmt.Fprintf(stdout, "Project created, but automatic seeding failed: %v\n", err)
	}
	_, err = fmt.Fprintf(stdout, "%s %s\n%s %s\n%s %s\n", styleFor(stdout).success("Created project"), styleFor(stdout).brand(name), styleFor(stdout).muted("Checkout:"), folder, styleFor(stdout).muted("Transaction:"), styleFor(stdout).hash(tx))
	return err
}
