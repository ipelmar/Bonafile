package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/ipelmar/bonafile/src/chain"
	"github.com/ipelmar/bonafile/src/project"
	"github.com/ipelmar/bonafile/src/storage"
)

func runBranch(ctx context.Context, service *project.Service, args []string, rpcEndpoint, from string, signer *chain.TransactionSigner, client *http.Client, stdout io.Writer) error {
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
	if len(args) > 0 {
		switch args[0] {
		case "create":
			if len(args) != 2 {
				return errors.New("usage: bonafile branch create <name>")
			}
			status, err := service.WorkStatus(ctx, currentName)
			if err != nil {
				return err
			}
			if len(status.Staged)+len(status.Unstaged)+len(status.Commits) > 0 {
				return errors.New("commit or restore local changes before creating and switching branches")
			}
			branchLabel := strings.TrimSpace(args[1])
			if project.IsPrivate(currentName) {
				branchLabel, err = service.PrivateLabel(storage.WithPrivateLabelBackend(ctx, currentName), branchLabel, false)
				if err != nil {
					return err
				}
			}
			branchName := repositoryName(currentName) + "@" + branchLabel
			tx, err := chain.CreateBranch(ctx, manifest, rpcEndpoint, from, currentName, branchLabel, signer, client)
			if err != nil {
				return err
			}
			if err := chain.WaitForTransaction(ctx, manifest, rpcEndpoint, tx, client); err != nil {
				return err
			}
			changes, err := chain.AcceptedChanges(ctx, manifest, rpcEndpoint, branchName, client)
			if err != nil {
				return err
			}
			if _, err := service.CheckoutBranch(ctx, currentName, branchName, changes); err != nil {
				return fmt.Errorf("branch created on-chain but checkout failed: %w", err)
			}
			_, err = fmt.Fprintf(stdout, "%s %s\n", styleFor(stdout).success("Created and switched to"), styleFor(stdout).brand(branchName))
			return err
		case "fork":
			if len(args) != 2 {
				return errors.New("usage: bonafile branch fork <project-name>")
			}
			forkName := strings.TrimSpace(args[1])
			if project.IsPrivate(currentName) {
				forkName, err = service.PrivateLabel(storage.WithPrivateLabelBackend(ctx, currentName), forkName, true)
				if err != nil {
					return err
				}
			}
			tx, err := chain.ForkProject(ctx, manifest, rpcEndpoint, from, currentName, forkName, signer, client)
			if err != nil {
				return err
			}
			if err := chain.WaitForTransaction(ctx, manifest, rpcEndpoint, tx, client); err != nil {
				return err
			}
			changes, err := chain.AcceptedChanges(ctx, manifest, rpcEndpoint, forkName, client)
			if err != nil {
				return err
			}
			parent, err := os.Getwd()
			if err != nil {
				return err
			}
			if _, err := service.Download(ctx, forkName, parent, changes); err != nil {
				return fmt.Errorf("fork created on-chain but download failed: %w", err)
			}
			_, err = fmt.Fprintf(stdout, "%s %s\n", styleFor(stdout).success("Forked"), styleFor(stdout).brand(forkName))
			return err
		default:
			return errors.New("usage: bonafile branch [create <name> | fork <project-name>]")
		}
	}
	branches, err := chain.RepositoryBranches(ctx, manifest, rpcEndpoint, currentName, client)
	if err != nil {
		return err
	}
	repository := repositoryName(currentName)
	style := styleFor(stdout)
	if _, err := fmt.Fprintf(stdout, "%s %s\n", style.heading("Branches"), style.brand(repository)); err != nil {
		return err
	}
	all := append([]string{repository}, branches...)
	for _, name := range all {
		label := "main"
		if name != repository {
			label = strings.TrimPrefix(name, repository+"@")
			if project.IsPrivate(name) {
				if display, err := service.ReadPrivateLabel(ctx, name); err == nil {
					label = display + " (" + label + ")"
				}
			}
		}
		marker := style.muted("  ")
		if name == currentName {
			marker = style.success("* ")
		}
		if name == currentName {
			label = style.success(label)
		}
		if _, err := fmt.Fprintf(stdout, "%s%s\n", marker, label); err != nil {
			return err
		}
	}
	return nil
}

func repositoryName(branch string) string {
	repository, _, found := strings.Cut(branch, "@")
	if found {
		return repository
	}
	return branch
}
