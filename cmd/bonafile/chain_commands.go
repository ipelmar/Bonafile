package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/ipelmar/bonafile/src/chain"
	"github.com/ipelmar/bonafile/src/project"
)

func deploymentManifest() (string, error) {
	manifest := os.Getenv("BONAFILE_CONTRACT_DEPLOYMENT")
	if manifest == "" {
		manifest = findLocalDeploymentManifest()
	}
	if manifest == "" {
		return "", errors.New("contract deployment not configured; set BONAFILE_CONTRACT_DEPLOYMENT to a deployment manifest")
	}
	return manifest, nil
}

func runPublish(ctx context.Context, service *project.Service, args []string, rpcEndpoint, from string, signer *chain.TransactionSigner, client *http.Client, stdout io.Writer) error {
	if len(args) != 0 {
		return errors.New("usage: bonafile publish")
	}
	name, err := attachCurrentCheckout(service)
	if err != nil {
		return err
	}
	status, err := service.WorkStatus(ctx, name)
	if err != nil {
		return err
	}
	if len(status.Commits) == 0 {
		return errors.New("there are no local commits to publish")
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	history, err := chain.AcceptedChanges(ctx, manifest, rpcEndpoint, name, client)
	if err != nil {
		return err
	}
	commit := status.Commits[0]
	cid, err := service.PublishCommit(ctx, name, commit.ID, history)
	if err != nil {
		return err
	}
	tx, err := chain.ProposeBranchCommit(ctx, manifest, rpcEndpoint, from, name, cid, history, signer, client)
	if err != nil {
		return err
	}
	if err := chain.WaitForTransaction(ctx, manifest, rpcEndpoint, tx, client); err != nil {
		return err
	}
	if err := service.ConfirmCommit(name, commit.ID, cid); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "%s %s\n%s %s\n", styleFor(stdout).success("Submitted for review"), styleFor(stdout).hash(cid), styleFor(stdout).muted("Transaction:"), styleFor(stdout).hash(tx))
	return err
}

func runReviews(ctx context.Context, service *project.Service, args []string, rpcEndpoint, account string, client *http.Client, stdout io.Writer) error {
	target := ""
	if len(args) > 1 {
		return errors.New("usage: bonafile reviews [project-or-branch]")
	}
	if len(args) == 1 {
		target = args[0]
	} else {
		name, _, err := currentProject()
		if err != nil {
			return err
		}
		target = name
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	pending, err := chain.ProjectChanges(ctx, manifest, rpcEndpoint, target, false, client)
	if err != nil {
		return err
	}
	style := styleFor(stdout)
	if len(pending) == 0 {
		_, err := fmt.Fprintf(stdout, "%s %s\n", style.muted("No pending reviews for"), style.brand(target))
		return err
	}
	if _, err := fmt.Fprintf(stdout, "%s %s\n", style.heading("Pending reviews for"), style.brand(target)); err != nil {
		return err
	}
	ctx, err = unlockCheckout(ctx, service, target)
	if err != nil {
		return err
	}
	for _, cid := range pending {
		info, _ := service.PatchInfo(ctx, cid)
		label := info.Title
		if label == "" {
			label = "Pending review"
		}
		if _, err := fmt.Fprintf(stdout, "  %s  %s\n", style.hash(cid), label); err != nil {
			return err
		}
		if info.Description != "" {
			fmt.Fprintln(stdout, "    "+info.Description)
		}
		review, readErr := chain.ReadReview(ctx, manifest, rpcEndpoint, target, cid, account, client)
		if readErr != nil {
			fmt.Fprintf(stdout, "    Review status unavailable: %v\n", readErr)
			continue
		}
		kind := "Commit"
		if review.Rebase {
			kind = "Rebase"
		} else if review.Source != "" {
			kind = "Merge"
		}
		fmt.Fprintf(stdout, "    %s  %s/%s VP  ·  %s\n", kind, review.Approvals, review.Required, review.Proposer.Hex())
		if review.Stale {
			fmt.Fprintln(stdout, "    Target history changed")
		} else if review.Voted {
			fmt.Fprintln(stdout, "    Approved by this account")
		}

	}
	return nil
}

func runVote(ctx context.Context, args []string, rpcEndpoint, from string, signer *chain.TransactionSigner, client *http.Client, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("bonafile vote", flag.ContinueOnError)
	flags.SetOutput(stderr)
	target := flags.String("project", "", "project or branch to vote on (defaults to current checkout)")
	approve := flags.Bool("approve", false, "approve the pending review")
	withdraw := flags.Bool("withdraw", false, "withdraw your existing approval")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if len(flags.Args()) != 1 || *approve == *withdraw {
		return errors.New("usage: bonafile vote (--approve | --withdraw) <cid>")
	}
	name := *target
	if name == "" {
		current, _, err := currentProject()
		if err != nil {
			return err
		}
		name = current
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	tx, err := chain.Vote(ctx, manifest, rpcEndpoint, from, name, flags.Args()[0], *approve, signer, client)
	if err != nil {
		return err
	}
	if err := chain.WaitForTransaction(ctx, manifest, rpcEndpoint, tx, client); err != nil {
		return err
	}
	verb := "Vote withdrawn"
	if *approve {
		verb = "Review approved"
	}
	_, err = fmt.Fprintf(stdout, "%s\n%s %s\n", styleFor(stdout).success(verb), styleFor(stdout).muted("Transaction:"), styleFor(stdout).hash(tx))
	return err
}

func runMerge(ctx context.Context, service *project.Service, args []string, rpcEndpoint, from string, signer *chain.TransactionSigner, client *http.Client, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("bonafile merge", flag.ContinueOnError)
	flags.SetOutput(stderr)
	title := flags.String("m", "", "merge title (required)")
	description := flags.String("description", "", "merge description")
	lease := flags.String("force-with-lease", "", "expected source and target history hashes (source:target)")
	var takeSource, takeTarget, remove, edited stringListFlag
	flags.Var(&takeSource, "theirs", "take source path")
	flags.Var(&takeTarget, "ours", "keep target path")
	flags.Var(&remove, "delete", "delete conflicting path")
	flags.Var(&edited, "manual", "use edited text from this checkout (root-relative path)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*title) == "" {
		return errors.New("merge title required; use -m <title>")
	}
	if len(flags.Args()) < 1 || len(flags.Args()) > 2 {
		return errors.New("usage: bonafile merge -m <title> <source-branch> [target-branch]")
	}
	target, _, err := currentProject()
	if err != nil {
		return err
	}
	source := flags.Args()[0]
	repository := repositoryName(target)
	if source == "main" {
		source = repository
	} else if !strings.Contains(source, "@") && source != repository {
		source = repository + "@" + source
	}
	if len(flags.Args()) == 2 {
		target = flags.Args()[1]
		if target == "main" {
			target = repository
		} else if !strings.Contains(target, "@") && target != repository {
			target = repository + "@" + target
		}
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	if project.IsPrivate(repository) {
		source, err = privateBranch(ctx, service, manifest, rpcEndpoint, repository, strings.TrimPrefix(source, repository+"@"), client)
		if err != nil {
			return err
		}
		target, err = privateBranch(ctx, service, manifest, rpcEndpoint, repository, strings.TrimPrefix(target, repository+"@"), client)
		if err != nil {
			return err
		}
	}
	sourceHistory, err := chain.AcceptedChanges(ctx, manifest, rpcEndpoint, source, client)
	if err != nil {
		return err
	}
	targetHistory, err := chain.AcceptedChanges(ctx, manifest, rpcEndpoint, target, client)
	if err != nil {
		return err
	}
	checkpointLength, err := chain.MergeCheckpointLength(ctx, manifest, rpcEndpoint, target, source, client)
	if err != nil {
		return err
	}
	if checkpointLength > uint64(len(sourceHistory)) {
		return errors.New("contract merge checkpoint is newer than the source history; update the local project")
	}
	var checkpoint []string
	if checkpointLength > 0 {
		checkpoint = sourceHistory[:checkpointLength]
	}
	sourceHash := fmt.Sprintf("%x", chain.HistoryHash(sourceHistory))
	targetHash := fmt.Sprintf("%x", chain.HistoryHash(targetHistory))
	expected := sourceHash + ":" + targetHash
	choices := map[string]string{}
	edits := map[string]string{}
	if *lease != "" && *lease != expected {
		return errors.New("merge lease expired; review the current histories again")
	}
	for action, paths := range map[string]stringListFlag{"source": takeSource, "target": takeTarget, "delete": remove, "edit": edited} {
		for _, path := range paths {
			if *lease == "" {
				return errors.New("explicit resolutions require --force-with-lease from the conflict report")
			}
			if _, exists := choices[path]; exists {
				return fmt.Errorf("duplicate resolution for %q", path)
			}
			choices[path] = action
			if action == "edit" {
				_, root, err := currentProject()
				if err != nil {
					return err
				}
				f, err := os.OpenInRoot(root, path)
				if err != nil {
					return err
				}
				data, err := io.ReadAll(f)
				f.Close()
				if err != nil {
					return err
				}
				edits[path] = string(data)
			}
		}
	}
	cid, err := service.ResolveMerge(ctx, targetHistory, sourceHistory, checkpoint, project.PatchInfo{Title: *title, Description: *description, SourceBranch: source, SourceHash: "0x" + sourceHash, TargetHash: "0x" + targetHash}, choices, edits)
	if err != nil {
		var conflicts *project.MergeConflicts
		if errors.As(err, &conflicts) {
			return fmt.Errorf("%w; retry with --force-with-lease %s and --ours, --theirs, --delete or --manual PATH for each conflict", err, expected)
		}
		return err
	}

	tx, err := chain.ProposeMerge(ctx, manifest, rpcEndpoint, from, source, target, cid, sourceHistory, targetHistory, signer, client)
	if err != nil {
		return err
	}
	if err := chain.WaitForTransaction(ctx, manifest, rpcEndpoint, tx, client); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "%s %s → %s\n%s %s\n", styleFor(stdout).success("Merge proposed"), styleFor(stdout).brand(source), styleFor(stdout).brand(target), styleFor(stdout).muted("Transaction:"), styleFor(stdout).hash(tx))
	return err
}
