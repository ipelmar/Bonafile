package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/ipelmar/bonafile/src/chain"
	"github.com/ipelmar/bonafile/src/project"
)

// Snapshot commands read accepted history without modifying or requiring a checkout.
func runSnapshot(ctx context.Context, service *project.Service, args []string, endpoint string, client *http.Client, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("bonafile snapshot", flag.ContinueOnError)
	flags.SetOutput(stderr)
	proposal := flags.String("proposal", "", "pending review CID")
	revision := flags.String("commit", "", "accepted commit CID (defaults to branch head)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() < 2 {
		return errors.New("usage: bonafile snapshot [--commit CID | --proposal CID] <project-or-branch> <history|list|readme|show PATH|diff|blame PATH|zip>")
	}
	name, action := flags.Arg(0), flags.Arg(1)
	takesPath := action == "show" || action == "blame"
	if (takesPath && flags.NArg() != 3) || (!takesPath && flags.NArg() != 2) {
		return errors.New("show and blame take one repository-relative path; other snapshot commands take none")
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	history, err := chain.AcceptedChanges(ctx, manifest, endpoint, name, client)
	if err != nil {
		return err
	}
	if len(history) == 0 {
		return fmt.Errorf("%s has no accepted revisions", name)
	}
	if *proposal != "" {
		if *revision != "" {
			return errors.New("choose either --proposal or --commit")
		}
		history, err = chain.ReviewHistory(ctx, manifest, endpoint, name, *proposal, history, client)
		if err != nil {
			return err
		}
	}
	if *revision != "" {
		index := slices.Index(history, *revision)
		if index < 0 {
			return fmt.Errorf("revision %q is outside accepted history", *revision)
		}
		history = history[:index+1]
	}
	ctx, err = unlockCheckout(ctx, service, name)
	if err != nil {
		return err
	}
	var content []byte
	switch action {
	case "diff":
		diffs, err := service.HistoryDiff(ctx, history, len(history)-1)
		if err != nil {
			return err
		}
		for _, diff := range diffs {
			if err := project.FormatDiff(out, diff); err != nil {
				return err
			}
		}
		return nil
	case "blame":
		lines, err := service.HistoryBlame(ctx, history, flags.Arg(2))
		if err != nil {
			return err
		}
		for _, line := range lines {
			if _, err := fmt.Fprintf(out, "%s %6d %s\n", line.CID, line.Number, line.Text); err != nil {
				return err
			}
		}
		return nil
	case "history":
		for _, cid := range history {
			info, err := service.PatchInfo(ctx, cid)
			if err != nil {
				return err
			}
			if _, err = fmt.Fprintf(out, "%s  %s\n", cid, info.Title); err != nil {
				return err
			}
			if info.Description != "" {
				if _, err = fmt.Fprintln(out, info.Description); err != nil {
					return err
				}
			}
		}
		return nil
	case "list", "readme":
		tree, err := service.Files(ctx, history)
		if err != nil {
			return err
		}
		if action == "list" {
			for _, path := range tree.Files {
				if _, err := fmt.Fprintln(out, path); err != nil {
					return err
				}
			}
			return nil
		}
		path := ""
		for _, candidate := range []string{"README.md", "README.markdown", "README", "README.txt"} {
			for _, file := range tree.Files {
				if strings.EqualFold(file, candidate) && !slices.Contains(tree.Directories, file) {
					path = file
					break
				}
			}
			if path != "" {
				break
			}
		}
		if path == "" {
			return errors.New("no root README at this revision")
		}
		content, err = service.FileBytes(ctx, path, history)
		if err != nil {
			return err
		}
	case "show":
		content, err = service.FileBytes(ctx, flags.Arg(2), history)
	case "zip":
		content, err = service.Archive(ctx, history)
	default:
		return fmt.Errorf("unknown snapshot action %q", action)
	}
	if err != nil {
		return err
	}
	_, err = out.Write(content)
	return err
}
