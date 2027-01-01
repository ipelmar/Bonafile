package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ipelmar/bonafile/src/chain"
	"github.com/ipelmar/bonafile/src/project"
)

func currentProject() (string, string, error) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	for directory := workingDirectory; ; directory = filepath.Dir(directory) {
		for _, file := range []string{
			filepath.Join(directory, ".patches", "HEAD.json"),
			filepath.Join(directory, ".patches", "project_details.json"),
		} {
			data, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			var metadata struct {
				Branch string `json:"branch"`
				Name   string `json:"project-name"`
			}
			if json.Unmarshal(data, &metadata) != nil {
				continue
			}
			if metadata.Branch != "" {
				return metadata.Branch, directory, nil
			}
			if metadata.Name != "" {
				return metadata.Name, directory, nil
			}
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}
	}
	return "", "", errors.New("no Bonafile checkout found; run this command from inside a project directory")
}

func attachCurrentCheckout(service *project.Service) (string, error) {
	name, workspace, err := currentProject()
	if err != nil {
		return "", err
	}
	if err := service.AttachCheckout(name, workspace); err != nil {
		return "", err
	}
	return name, nil
}

func runStage(ctx context.Context, service *project.Service, command string, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("bonafile "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	all := flags.Bool("all", false, "select all changes")
	if err := flags.Parse(args); err != nil {
		return err
	}
	name, err := attachCurrentCheckout(service)
	if err != nil {
		return err
	}
	paths := flags.Args()
	if *all && len(paths) > 0 {
		return errors.New("use either --all or explicit paths, not both")
	}
	if len(paths) == 0 && !*all {
		return fmt.Errorf("usage: bonafile %s [--all] [paths…]", command)
	}
	paths, err = checkoutPaths(paths)
	if err != nil {
		return err
	}
	if err := service.Stage(ctx, name, paths, *all, command == "unstage"); err != nil {
		return err
	}
	style := styleFor(stdout)
	verb := "Staged"
	if command == "unstage" {
		verb = "Unstaged"
	}
	_, err = fmt.Fprintf(stdout, "%s changes in %s\n", style.success(verb), style.brand(name))
	return err
}

type stringListFlag []string

func (s *stringListFlag) String() string         { return strings.Join(*s, ",") }
func (s *stringListFlag) Set(value string) error { *s = append(*s, value); return nil }

func runCommit(ctx context.Context, service *project.Service, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("bonafile commit", flag.ContinueOnError)
	flags.SetOutput(stderr)
	message := flags.String("m", "", "commit title (required)")
	flags.StringVar(message, "message", "", "commit title (required)")
	description := flags.String("description", "", "commit description")
	amend := flags.Bool("amend", false, "combine staged changes with the last unpublished commit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if len(flags.Args()) != 0 {
		return errors.New("commit uses the checkout in the current directory and takes no project name")
	}
	if strings.TrimSpace(*message) == "" && !*amend {
		return errors.New("commit title required; use -m <title>")
	}
	name, err := attachCurrentCheckout(service)
	if err != nil {
		return err
	}
	commit, err := service.Commit(ctx, name, *message, *description, *amend)
	if err != nil {
		return err
	}
	style := styleFor(stdout)
	_, err = fmt.Fprintf(stdout, "[%s] %s\n", style.hash(commit.ID), style.success(commit.Message))
	return err
}

func runCheckout(ctx context.Context, service *project.Service, args []string, rpcEndpoint string, client *http.Client, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: bonafile checkout <branch>")
	}
	currentName, workspace, err := currentProject()
	if err != nil {
		return err
	}
	if err := service.AttachCheckout(currentName, workspace); err != nil {
		return err
	}
	manifest := os.Getenv("BONAFILE_CONTRACT_DEPLOYMENT")
	if manifest == "" {
		manifest = findLocalDeploymentManifest()
	}
	if manifest == "" {
		return errors.New("contract deployment not configured; set BONAFILE_CONTRACT_DEPLOYMENT to a deployment manifest")
	}
	branch := args[0]
	repository := repositoryName(currentName)
	if project.IsPrivate(currentName) {
		branch, err = privateBranch(ctx, service, manifest, rpcEndpoint, repository, branch, client)
		if err != nil {
			return err
		}
	} else if branch == "main" {
		branch = repository
	} else if !strings.Contains(branch, "@") && branch != repository {
		branches, err := chain.RepositoryBranches(ctx, manifest, rpcEndpoint, currentName, client)
		if err != nil {
			return err
		}
		qualified := repository + "@" + branch
		if !slices.Contains(branches, qualified) {
			return fmt.Errorf("unknown branch %q; run `bonafile branch` to list branches", branch)
		}
		branch = qualified
	}
	changes, err := chain.AcceptedChanges(ctx, manifest, rpcEndpoint, branch, client)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		return fmt.Errorf("branch %q has no accepted changes", branch)
	}
	path, err := service.CheckoutBranch(ctx, currentName, branch, changes)
	if err != nil {
		return err
	}
	style := styleFor(stdout)
	_, err = fmt.Fprintf(stdout, "%s %s\n%s %s\n", style.success("Switched to branch"), style.brand(branch), style.muted("Working directory:"), path)
	return err
}

func runClone(ctx context.Context, service *project.Service, args []string, rpcEndpoint string, client *http.Client, stdout io.Writer, seed func(string) error) error {
	flags := flag.NewFlagSet("clone", flag.ContinueOnError)
	flags.SetOutput(stdout)
	seedClone := flags.Bool("seed", false, "seed the checkout after cloning (off by default)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("usage: bonafile clone [--seed] <project-name>")
	}
	name := flags.Arg(0)
	ctx, err := unlockCheckout(ctx, service, name)
	if err != nil {
		return err
	}
	manifest := os.Getenv("BONAFILE_CONTRACT_DEPLOYMENT")
	if manifest == "" {
		manifest = findLocalDeploymentManifest()
	}
	if manifest == "" {
		return errors.New("contract deployment not configured; set BONAFILE_CONTRACT_DEPLOYMENT to a deployment manifest")
	}
	changes, err := chain.AcceptedChanges(ctx, manifest, rpcEndpoint, name, client)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		return fmt.Errorf("project %q has no accepted changes to clone", name)
	}
	parent, err := os.Getwd()
	if err != nil {
		return err
	}
	result, err := service.Download(ctx, name, parent, changes)
	if err != nil {
		return err
	}
	destination := filepath.Join(parent, name)
	style := styleFor(stdout)
	if result == project.Current {
		_, err = fmt.Fprintf(stdout, "%s is already downloaded at %s\n", style.warning(name), destination)
	} else {
		_, err = fmt.Fprintf(stdout, "%s %s\n%s %s\n", style.success("Cloned"), style.brand(name), style.muted("Location:"), destination)
	}
	if err != nil {
		return err
	}
	if *seedClone {
		if seed == nil {
			return fmt.Errorf("checkout saved at %s; seeding is unavailable", destination)
		}
		if err := seed(name); err != nil {
			return fmt.Errorf("checkout saved at %s; seeding failed (retry in bonafile services): %w", destination, err)
		}
		_, err = fmt.Fprintln(stdout, style.success("Seeding enabled."))
		return err
	}
	_, err = fmt.Fprintln(stdout, style.muted("Cloning does not enable seeding. To seed the checkout, open `bonafile services` from this directory and select the project. Press r to refresh an open menu."))
	return err
}
