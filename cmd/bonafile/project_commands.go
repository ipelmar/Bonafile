package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/src/chain"
)

func runProjects(ctx context.Context, args []string, endpoint string, client *http.Client, stdout io.Writer) error {
	if len(args) != 0 {
		return errors.New("usage: bonafile projects")
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	projects, err := chain.Projects(ctx, manifest, endpoint, client)
	if err != nil {
		return err
	}
	style := styleFor(stdout)
	if len(projects) == 0 {
		_, err := fmt.Fprintln(stdout, style.muted("No projects found"))
		return err
	}
	for _, name := range projects {
		if _, err := fmt.Fprintln(stdout, style.brand(name)); err != nil {
			return err
		}
	}
	return nil
}

func runInfo(ctx context.Context, args []string, endpoint string, client *http.Client, stdout io.Writer) error {
	name := ""
	if len(args) > 1 {
		return errors.New("usage: bonafile info [project-or-branch]")
	}
	if len(args) == 1 {
		name = args[0]
	} else {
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
	history, err := chain.AcceptedChanges(ctx, manifest, endpoint, name, client)
	if err != nil {
		return err
	}
	contributors, err := chain.Participants(ctx, manifest, endpoint, name, client)
	if err != nil {
		return err
	}
	total, err := chain.TokenValue(ctx, manifest, endpoint, "getTotalTokens(string)", "", name, client)
	if err != nil {
		return err
	}
	style := styleFor(stdout)
	_, err = fmt.Fprintf(stdout, "%s\n  Accepted commits  %d\n  Contributors      %d\n  Voting tokens     %s\n", style.heading(name), len(history), len(contributors), total.String())
	return err
}

func runContributors(ctx context.Context, args []string, endpoint, from string, client *http.Client, stdout io.Writer) error {
	name, err := oneProjectArg(args)
	if err != nil {
		return err
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	contributors, err := chain.Participants(ctx, manifest, endpoint, name, client)
	if err != nil {
		return err
	}
	style := styleFor(stdout)
	if _, err := fmt.Fprintf(stdout, "%s\n", style.heading("Contributors · "+name)); err != nil {
		return err
	}
	if len(contributors) == 0 {
		_, err := fmt.Fprintln(stdout, style.muted("No contributors"))
		return err
	}
	for _, account := range contributors {
		balance, err := chain.TokenValue(ctx, manifest, endpoint, "getBalance(address,string)", account, name, client)
		if err != nil {
			return err
		}
		marker := " "
		if strings.EqualFold(from, account) {
			marker = "*"
		}
		if _, err := fmt.Fprintf(stdout, " %s %s  %s tokens\n", marker, style.brand(account), balance.String()); err != nil {
			return err
		}
	}
	return nil
}

func runDistribution(ctx context.Context, args []string, endpoint, from string, signer *chain.TransactionSigner, client *http.Client, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "show" {
		projectArgs := []string(nil)
		if len(args) > 0 {
			projectArgs = args[1:]
		}
		name, err := oneProjectArg(projectArgs)
		if err != nil {
			return err
		}
		manifest, err := deploymentManifest()
		if err != nil {
			return err
		}
		account, err := chain.AccountForDeployment(ctx, manifest, endpoint, from, client)
		if err != nil {
			return err
		}
		balance, err := chain.TokenValue(ctx, manifest, endpoint, "getBalance(address,string)", account, name, client)
		if err != nil {
			return err
		}
		budget, err := chain.TokenValue(ctx, manifest, endpoint, "getDistributionBalanceOf(address,string)", account, name, client)
		if err != nil {
			return err
		}
		pending, err := chain.TokenValue(ctx, manifest, endpoint, "getPendingTokens(address,string)", account, name, client)
		if err != nil {
			return err
		}
		total, err := chain.TokenValue(ctx, manifest, endpoint, "getTotalTokens(string)", "", name, client)
		if err != nil {
			return err
		}
		deadline, err := chain.TokenValue(ctx, manifest, endpoint, "getLastDistriubtionTime(string)", "", name, client)
		if err != nil {
			return err
		}
		when := time.Unix(deadline.Int64(), 0).Local().Format(time.RFC3339)
		style := styleFor(stdout)
		_, err = fmt.Fprintf(stdout, "%s\n  Account          %s\n  Voting power     %s / %s\n  Available to give %s\n  Pending claim    %s\n  Round closes     %s\n", style.heading("Distribution · "+name), style.brand(account), balance, total, budget, pending, when)
		return err
	}
	name, err := oneProjectArg(nil)
	if err != nil {
		return err
	}
	manifest, err := deploymentManifest()
	if err != nil {
		return err
	}
	switch args[0] {
	case "start", "claim":
		if len(args) != 1 {
			return errors.New("usage: bonafile distribution start | claim")
		}
		account, err := chain.AccountForDeployment(ctx, manifest, endpoint, from, client)
		if err != nil {
			return err
		}
		var tx string
		if args[0] == "start" {
			tx, err = chain.StartDistribution(ctx, manifest, endpoint, account, name, signer, client)
		} else {
			tx, err = chain.ClaimTokens(ctx, manifest, endpoint, account, name, signer, client)
		}
		if err != nil {
			return err
		}
		if err := chain.WaitForTransaction(ctx, manifest, endpoint, tx, client); err != nil {
			return err
		}
		verb := "Started distribution round"
		if args[0] == "claim" {
			verb = "Claimed pending tokens"
		}
		_, err = fmt.Fprintf(stdout, "%s\n%s %s\n", styleFor(stdout).success(verb), styleFor(stdout).muted("Transaction:"), styleFor(stdout).hash(tx))
		return err
	case "give":
		if len(args) < 2 {
			return errors.New("usage: bonafile distribution give <address=amount>…")
		}
		account, err := chain.AccountForDeployment(ctx, manifest, endpoint, from, client)
		if err != nil {
			return err
		}
		recipients := make([]string, 0, len(args)-1)
		amounts := make([]*big.Int, 0, len(args)-1)
		for _, grant := range args[1:] {
			address, amountText, ok := strings.Cut(grant, "=")
			amount, valid := new(big.Int).SetString(amountText, 10)
			if !ok || !valid || amount.Sign() <= 0 {
				return fmt.Errorf("invalid grant %q; use address=positive-whole-token-amount", grant)
			}
			recipients, amounts = append(recipients, address), append(amounts, amount)
		}
		tx, err := chain.DistributeTokens(ctx, manifest, endpoint, account, name, recipients, amounts, signer, client)
		if err != nil {
			return err
		}
		if err := chain.WaitForTransaction(ctx, manifest, endpoint, tx, client); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "%s\n%s %s\n", styleFor(stdout).success("Voting power distributed"), styleFor(stdout).muted("Transaction:"), styleFor(stdout).hash(tx))
		return err
	default:
		return errors.New("usage: bonafile distribution [show [project] | give <address=amount>… | start | claim]")
	}
}

func oneProjectArg(args []string) (string, error) {
	if len(args) > 1 {
		return "", errors.New("use the current checkout or provide one project name")
	}
	if len(args) == 1 {
		return args[0], nil
	}
	name, _, err := currentProject()
	return name, err
}
