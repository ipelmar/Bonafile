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

func runRebase(ctx context.Context, s *project.Service, args []string, rpc, from string, signer *chain.TransactionSigner, client *http.Client, out io.Writer) error {
	f := flag.NewFlagSet("bonafile rebase", flag.ContinueOnError)
	q := project.RebaseRequest{Choices: map[string]string{}}
	f.IntVar(&q.Revision, "restore", 0, "restore a local reflog entry")
	modes := map[string]*bool{}
	for _, mode := range []string{"continue", "skip", "abort", "status", "publish", "preview", "log"} {
		modes[mode] = f.Bool(mode, false, mode+" rebase")
	}
	for _, choice := range []string{"ours", "theirs", "manual"} {
		f.Func(choice, "resolve a checkout-relative conflict path", func(path string) error {
			if _, exists := q.Choices[path]; exists {
				return fmt.Errorf("duplicate resolution for %s", path)
			}
			q.Choices[path] = choice
			return nil
		})
	}
	f.SetOutput(out)
	f.Usage = func() {
		fmt.Fprintln(out, "Usage: bonafile rebase [--preview] <branch> | --status | --publish | --continue | --skip | --abort | --restore N")
		fmt.Fprintln(out, "Resolve each conflict with --continue --ours PATH (new base), --theirs PATH (replayed commit), or --manual PATH (edited file).")
		fmt.Fprintln(out, "Run bonafile reflog to list local revisions.")
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if q.Revision != 0 {
		q.Action = "restore"
	}
	for mode, active := range modes {
		if *active {
			if q.Action != "" {
				return errors.New("choose one rebase operation")
			}
			q.Action = mode
		}
	}
	if q.Action == "" {
		q.Action = "start"
	}
	if len(q.Choices) > 0 && q.Action != "continue" {
		return errors.New("use --continue with conflict choices")
	}
	name, err := attachCurrentCheckout(s)
	if err != nil {
		return err
	}
	manifest, manifestErr := deploymentManifest()
	load := func(branch string) ([]string, error) {
		if manifestErr != nil {
			return nil, manifestErr
		}
		return chain.AcceptedChanges(ctx, manifest, rpc, branch, client)
	}
	if q.Action == "start" || q.Action == "preview" {
		if f.NArg() != 1 {
			return errors.New("usage: bonafile rebase [--preview] <branch>")
		}
		q.Onto = f.Arg(0)
		repo := repositoryName(name)
		if project.IsPrivate(name) {
			if manifestErr != nil {
				return manifestErr
			}
			q.Onto, err = privateBranch(ctx, s, manifest, rpc, repo, q.Onto, client)
			if err != nil {
				return err
			}
		} else if q.Onto == "main" {
			q.Onto = repo
		} else if !strings.Contains(q.Onto, "@") && q.Onto != repo {
			q.Onto = repo + "@" + q.Onto
		}
		q.Accepted, err = load(name)
		if err != nil {
			return err
		}
		q.Base = q.Accepted
		if q.Onto != name {
			q.Base, err = load(q.Onto)
			if err != nil {
				return err
			}
		}
	} else if f.NArg() != 0 {
		return errors.New("unexpected argument to rebase")
	} else if q.Action == "continue" {
		state, err := s.Rebase(ctx, name, project.RebaseRequest{Action: "status"})
		if err != nil {
			return err
		}
		if state.Progress != nil && state.Progress.Ready {
			q.Accepted, err = load(name)
			if err != nil {
				return err
			}
		}
	}
	if q.Action == "publish" {
		if manifestErr != nil {
			return manifestErr
		}
		if err := chain.CheckRebaseDeployment(manifest); err != nil {
			return err
		}
	}
	result, err := s.Rebase(ctx, name, q)
	if err != nil {
		return err
	}
	if q.Action == "log" {
		for i, r := range result.Log {
			fmt.Fprintf(out, "%d  %s  %s  %d local commits\n", i+1, r.At.Local().Format("2006-01-02 15:04"), r.Reason, len(r.Commits))
		}
		if len(result.Log) == 0 {
			fmt.Fprintln(out, "No saved revisions")
		}
		return nil
	}
	if p := result.Proposal; p != nil {
		pending, err := chain.ProjectChanges(ctx, manifest, rpc, name, false, client)
		if err != nil {
			return err
		}
		if slices.Contains(pending, p.CID) {
			fmt.Fprintln(out, "Already submitted for review", p.CID)
			return nil
		}
		tx, err := chain.ProposeRebase(ctx, manifest, rpc, from, signer, client, p.Branch, p.Onto, p.CID, p.Rewritten, p.Original, p.Base)
		if err != nil {
			return err
		}
		if err = chain.WaitForTransaction(ctx, manifest, rpc, tx, client); err != nil {
			return err
		}
		fmt.Fprintln(out, "Rebase submitted for review", p.CID)
		return nil
	}
	fmt.Fprintln(out, result.Message)
	for _, title := range result.Preview {
		fmt.Fprintln(out, "  ", title)
	}
	if r := result.Progress; r != nil {
		fmt.Fprintf(out, "Onto %s · %d/%d replayed  %s\n", r.Onto, r.Step, r.Total, r.Title)
		for _, path := range r.Conflicts {
			fmt.Fprintln(out, "  conflict", path)
		}
		if r.Ready {
			fmt.Fprintln(out, "Use rebase --publish to propose, then rebase --continue after approval.")
		} else if len(r.Conflicts) > 0 {
			fmt.Fprintln(out, "Use rebase --continue with --ours PATH (new base), --theirs PATH (replayed commit), or --manual PATH. Or use --skip / --abort.")
		}
	}
	return nil
}
