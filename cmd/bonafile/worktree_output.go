package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/ipelmar/bonafile/src/project"
)

func printStatus(out io.Writer, name string, status project.WorkStatus) error {
	style := styleFor(out)
	if _, err := fmt.Fprintf(out, "%s %s\n", style.muted("On project"), style.brand(name)); err != nil {
		return err
	}
	if r := status.Rebase; r != nil {
		fmt.Fprintf(out, "%s %s (%d/%d) · bonafile rebase --status\n", style.warning("Rebasing onto"), r.Onto, r.Step, r.Total)
	}
	printChanges := func(title string, changes []project.PathChange, titleColor, defaultColor func(string) string) error {
		if _, err := fmt.Fprintf(out, "\n%s %s\n", titleColor(title), style.muted(fmt.Sprintf("(%d)", len(changes)))); err != nil {
			return err
		}
		for _, change := range changes {
			path := change.Path
			if change.Directory {
				path += "/"
			}
			marker := "~"
			markerColor := defaultColor
			switch change.Kind {
			case "added":
				marker = "+"
				markerColor = style.success
			case "deleted":
				marker = "-"
				markerColor = style.error
			case "modified":
				markerColor = style.warning
			}
			if _, err := fmt.Fprintf(out, "  %s %s\n", markerColor(marker), path); err != nil {
				return err
			}
		}
		if len(changes) == 0 {
			_, err := fmt.Fprintln(out, "  "+style.muted("No changes"))
			return err
		}
		return nil
	}
	if err := printChanges("Staged", status.Staged, style.success, style.success); err != nil {
		return err
	}
	if err := printChanges("Unstaged", status.Unstaged, style.warning, style.warning); err != nil {
		return err
	}
	if len(status.Commits) > 0 {
		if _, err := fmt.Fprintf(out, "\n%s %s\n", style.heading("Local commits"), style.muted(fmt.Sprintf("(%d)", len(status.Commits)))); err != nil {
			return err
		}
		for _, commit := range status.Commits {
			if _, err := fmt.Fprintf(out, "  %s %s\n", style.hash(commit.ID), commit.Message); err != nil {
				return err
			}
		}
	}
	return nil
}

func printLog(out io.Writer, commits []project.LocalCommit) error {
	style := styleFor(out)
	if len(commits) == 0 {
		_, err := fmt.Fprintln(out, style.muted("No local commits."))
		return err
	}
	for index := len(commits) - 1; index >= 0; index-- {
		commit := commits[index]
		if _, err := fmt.Fprintf(out, "%s %s\n    %s\n", style.muted("commit"), style.hash(commit.ID), style.success(commit.Message)); err != nil {
			return err
		}
		if commit.Description != "" {
			if _, err := fmt.Fprintf(out, "\n    %s\n", strings.ReplaceAll(commit.Description, "\n", "\n    ")); err != nil {
				return err
			}
		}
		if commit.CID != "" {
			state := "published"
			if commit.Submitted {
				state = "awaiting acceptance"
			}
			stateColor := style.muted
			if commit.Submitted {
				stateColor = style.warning
			}
			if _, err := fmt.Fprintf(out, "    %s · %s\n", style.hash(commit.CID), stateColor(state)); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(out); err != nil {
			return err
		}
	}
	return nil
}
