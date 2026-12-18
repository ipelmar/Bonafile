// Command bonafile provides local Git-like workflows and hosts the Bonafile web client.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ipelmar/bonafile/src/chain"
	"github.com/ipelmar/bonafile/src/config"
	"github.com/ipelmar/bonafile/src/daemon"
	"github.com/ipelmar/bonafile/src/ipfs"
	"github.com/ipelmar/bonafile/src/localapi"
	"github.com/ipelmar/bonafile/src/project"
	"github.com/ipelmar/bonafile/src/services"
)

const version = "0.2.0"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer func() {
		if process := os.Getenv("BONAFILE_MANAGED_PROCESS"); process != "" {
			if manager, err := daemon.New(); err == nil {
				manager.RemoveIfSelf(process)
			}
		}
	}()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		style := styleFor(os.Stderr)
		fmt.Fprintln(os.Stderr, style.error("bonafile:"), err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	endpoint := os.Getenv("BONAFILE_IPFS_API")
	if endpoint == "" {
		endpoint = config.DefaultIPFSAPI
	}
	if os.Getenv("BONAFILE_CONTRACT_DEPLOYMENT") == "" {
		if manifest := findLocalDeploymentManifest(); manifest != "" {
			_ = os.Setenv("BONAFILE_CONTRACT_DEPLOYMENT", manifest)
		}
	}
	projectsDirectory := defaultProjectsDirectory()
	chainEndpoint := os.Getenv("BONAFILE_CHAIN_RPC")
	chainAccount := os.Getenv("BONAFILE_FROM")
	keystoreDirectory := defaultKeystoreDirectory()
	flags := flag.NewFlagSet("bonafile", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&endpoint, "ipfs-api", endpoint, "Kubo HTTP RPC base URL")
	flags.StringVar(&chainEndpoint, "chain-rpc", chainEndpoint, "Ethereum JSON-RPC URL for project lookup")
	flags.StringVar(&chainAccount, "from", chainAccount, "wallet address for contract transactions")
	flags.StringVar(&keystoreDirectory, "keystore", keystoreDirectory, "encrypted local wallet directory")
	timeout := flags.Duration("timeout", config.DefaultOperationTimeout, "operation timeout")
	listen := flags.String("listen", config.DefaultLocalHTTPAddress, "local web server address")
	state := flags.String("projects", projectsDirectory, "local project registry directory")
	webDirectory, err := defaultWebDirectory()
	if err != nil {
		return err
	}
	web := flags.String("web", webDirectory, "React production build directory")
	webOrigins := flags.String("web-origins", os.Getenv("BONAFILE_WEB_ORIGINS"), "comma-separated IPFS site origins allowed to use this local API")
	flags.Usage = func() { printUsage(stderr) }
	if err := flags.Parse(args); err != nil {
		return err
	}
	args = flags.Args()
	if *timeout <= 0 {
		return errors.New("timeout must be positive")
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		if isTerminal(os.Stdin) && isTerminal(os.Stdout) {
			return runHelpBrowser(os.Stdin, stdout)
		}
		printUsage(stdout)
		return nil
	}
	if args[0] == "version" || args[0] == "--version" {
		_, err := fmt.Fprintf(stdout, "bonafile %s\n", version)
		return err
	}

	httpClient := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	store, err := ipfs.NewKubo(endpoint, httpClient)
	if err != nil {
		return err
	}
	command, commandArgs := args[0], args[1:]
	if command == "wallet" {
		return runWallet(commandArgs, keystoreDirectory, stdout, stderr)
	}
	if command == "run-client" {
		if len(commandArgs) == 0 {
			return serve(ctx, endpoint, *listen, *state, *web, splitOrigins(*webOrigins), *timeout, store, stderr)
		}
		return errors.New("invalid run-client arguments")
	}
	if command == "ipfs" {
		return runIPFS(ctx, commandArgs, *timeout, store, stdout, stderr)
	}
	if command == "services" {
		registry, err := project.New(*state, store)
		if err != nil {
			return err
		}
		controller, err := services.New(services.Options{
			Endpoint: endpoint, ListenAddress: *listen, Projects: *state,
			WebDirectory: *web, WebOrigins: splitOrigins(*webOrigins),
			ChainManifest: os.Getenv("BONAFILE_CONTRACT_DEPLOYMENT"), ChainEndpoint: chainEndpoint, Timeout: *timeout,
		}, store, registry)
		if err != nil {
			return err
		}
		return runServicesMenu(ctx, *timeout, controller, os.Stdin, stdout)
	}
	service, err := project.New(*state, store)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	txSigner, err := prepareTransactionSigner(keystoreDirectory, chainAccount, args, stderr)
	if err != nil {
		return err
	}
	if txSigner != nil {
		chainAccount = txSigner.From
	}

	switch command {
	case "create", "init", "projects", "info", "contributors", "distribution":
	case "clone":
		if len(commandArgs) == 1 {
			ctx, err = unlockCheckout(ctx, service, commandArgs[0])
		}
	default:
		if name, _, lookupErr := currentProject(); lookupErr == nil {
			ctx, err = unlockCheckout(ctx, service, name)
		}
	}
	if err != nil {
		return err
	}

	switch command {
	case "create":
		return runCreate(ctx, service, commandArgs, chainEndpoint, chainAccount, txSigner, httpClient, stdout)
	case "init":
		if len(commandArgs) != 2 {
			return errors.New("usage: bonafile init <project> <existing-folder>")
		}
		cid, err := service.Create(ctx, commandArgs[0], commandArgs[1])
		if err != nil {
			return err
		}
		style := styleFor(stdout)
		_, err = fmt.Fprintf(stdout, "%s %s at %s\n%s %s\n", style.success("Initialized"), style.brand(commandArgs[0]), commandArgs[1], style.muted("Base snapshot:"), style.hash(cid))
		return err
	case "status":
		if len(commandArgs) != 0 {
			return errors.New("status uses the checkout in the current directory and takes no project name")
		}
		name, err := attachCurrentCheckout(service)
		if err != nil {
			return err
		}
		status, err := service.WorkStatus(ctx, name)
		if err != nil {
			return err
		}
		return printStatus(stdout, name, status)
	case "stage", "unstage":
		return runStage(ctx, service, command, commandArgs, stdout, stderr)
	case "diff":
		return runDiff(ctx, service, commandArgs, chainEndpoint, httpClient, stdout, stderr)
	case "blame":
		return runBlame(ctx, service, commandArgs, chainEndpoint, httpClient, stdout)
	case "restore":
		return runRestore(ctx, service, commandArgs, stdout, stderr)
	case "update":
		return runUpdate(ctx, service, commandArgs, chainEndpoint, httpClient, stdout, stderr)
	case "commit":
		return runCommit(ctx, service, commandArgs, stdout, stderr)
	case "rebase", "reflog":
		if command == "reflog" {
			if len(commandArgs) != 0 {
				return errors.New("usage: bonafile reflog")
			}
			commandArgs = []string{"--log"}
		}
		return runRebase(ctx, service, commandArgs, chainEndpoint, chainAccount, txSigner, httpClient, stdout)
	case "checkout":
		return runCheckout(ctx, service, commandArgs, chainEndpoint, httpClient, stdout)
	case "branch":
		return runBranch(ctx, service, commandArgs, chainEndpoint, chainAccount, txSigner, httpClient, stdout)
	case "publish":
		return runPublish(ctx, service, commandArgs, chainEndpoint, chainAccount, txSigner, httpClient, stdout)
	case "reviews":
		return runReviews(ctx, service, commandArgs, chainEndpoint, httpClient, stdout)
	case "vote":
		return runVote(ctx, commandArgs, chainEndpoint, chainAccount, txSigner, httpClient, stdout, stderr)
	case "merge":
		return runMerge(ctx, service, commandArgs, chainEndpoint, chainAccount, txSigner, httpClient, stdout, stderr)
	case "projects":
		return runProjects(ctx, commandArgs, chainEndpoint, httpClient, stdout)
	case "info":
		return runInfo(ctx, commandArgs, chainEndpoint, httpClient, stdout)
	case "contributors":
		return runContributors(ctx, commandArgs, chainEndpoint, chainAccount, httpClient, stdout)
	case "distribution":
		return runDistribution(ctx, commandArgs, chainEndpoint, chainAccount, txSigner, httpClient, stdout)
	case "log":
		if len(commandArgs) != 0 {
			return errors.New("log uses the checkout in the current directory and takes no project name")
		}
		name, err := attachCurrentCheckout(service)
		if err != nil {
			return err
		}
		status, err := service.WorkStatus(ctx, name)
		if err != nil {
			return err
		}
		return printLog(stdout, status.Commits)
	case "clone":
		return runClone(ctx, service, commandArgs, chainEndpoint, httpClient, stdout)
	default:
		printUsage(stderr)
		return fmt.Errorf("unknown command %q", command)
	}
}

func defaultProjectsDirectory() string {
	configured := os.Getenv("BONAFILE_PROJECTS")
	if configured != "" {
		return configured
	}
	if manifest := findLocalDeploymentManifest(); manifest != "" {
		var deployment struct {
			Address string `json:"address"`
			ChainID int    `json:"chainId"`
		}
		if data, err := os.ReadFile(manifest); err == nil && json.Unmarshal(data, &deployment) == nil && deployment.ChainID == config.LocalChainID && len(deployment.Address) == 42 {
			stateName := fmt.Sprintf("%d-%s", deployment.ChainID, strings.ToLower(deployment.Address))
			if root := deploymentRepositoryRoot(manifest); root != "" {
				return filepath.Join(root, "src", "deployment-state", stateName)
			}
			base, err := os.UserConfigDir()
			if err == nil {
				return filepath.Join(base, "bonafile", "deployment-state", stateName)
			}
		}
	}
	if _, err := os.Stat(filepath.Join("src", "state")); err == nil {
		return filepath.Join("src", "state")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(".bonafile", "projects")
	}
	return filepath.Join(base, "bonafile", "projects")
}

func findLocalDeploymentManifest() string {
	if configured := os.Getenv("BONAFILE_CONTRACT_DEPLOYMENT"); configured != "" {
		if info, err := os.Stat(configured); err == nil && info.Mode().IsRegular() {
			return configured
		}
	}
	if workingDirectory, err := os.Getwd(); err == nil {
		for directory := workingDirectory; ; directory = filepath.Dir(directory) {
			if manifest := newestLocalManifest(filepath.Join(directory, "src", "contracts", "deployments")); manifest != "" {
				return manifest
			}
			parent := filepath.Dir(directory)
			if parent == directory {
				break
			}
		}
	}
	if executable, err := os.Executable(); err == nil {
		installed := filepath.Join(filepath.Dir(executable), "..", "share", "bonafile", "local-deployment.json")
		if info, err := os.Stat(installed); err == nil && info.Mode().IsRegular() {
			return filepath.Clean(installed)
		}
	}
	return ""
}

func newestLocalManifest(directory string) string {
	matches, _ := filepath.Glob(filepath.Join(directory, "localhost-local-*.json"))
	if len(matches) == 0 {
		return ""
	}
	latest := matches[0]
	for _, candidate := range matches[1:] {
		latestInfo, latestErr := os.Stat(latest)
		candidateInfo, candidateErr := os.Stat(candidate)
		if candidateErr == nil && (latestErr != nil || candidateInfo.ModTime().After(latestInfo.ModTime())) {
			latest = candidate
		}
	}
	return latest
}

func deploymentRepositoryRoot(manifest string) string {
	root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(manifest))))
	if info, err := os.Stat(filepath.Join(root, "src", "contracts", "hardhat.config.js")); err == nil && info.Mode().IsRegular() {
		return root
	}
	return ""
}

func defaultWebDirectory() (string, error) {
	if configured := os.Getenv("BONAFILE_WEB_DIR"); configured != "" {
		return configured, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	installed := filepath.Join(filepath.Dir(executable), "..", "share", "bonafile", "webapp")
	if info, err := os.Stat(filepath.Join(installed, "index.html")); err == nil && info.Mode().IsRegular() {
		return filepath.Clean(installed), nil
	}
	return "src/webapp/build", nil
}

func printUsage(out io.Writer) {
	style := styleFor(out)
	const border = "────────────────────────────────────────────────────────────────────────────"
	fmt.Fprintf(out, "%s\n%s\n", style.brand("◆  BONAFILE"), style.muted("   Decentralized project history · IPFS + Ethereum"))
	fmt.Fprintf(out, "%s\n%s\n\n", style.muted(border), style.heading("   Your code, your history, shared peer to peer."))
	fmt.Fprintf(out, "%s  bonafile [global flags] <command> [arguments]\n", style.heading("USAGE"))
	fmt.Fprintf(out, "   %s  %s\n\n", style.muted("Try"), style.brand("bonafile status   ·   bonafile services   ·   bonafile help"))
	fmt.Fprintf(out, "%s\n", style.heading("WORKSPACE"))
	fmt.Fprintln(out, `  services                 Manage the local app and per-project IPFS seeding
  create [--private] <name> [folder]   Create a project locally and publish it on-chain
  clone <project-name>     Download a project into the current directory
  init <project> <folder>  Track an existing folder and store its base snapshot
  status                   Show staged, unstaged, and local commits for this checkout
  stage [paths…]           Stage paths in this checkout (use --all to stage everything)
  unstage [paths…]         Remove paths from the index (use --all to unstage everything)
  diff [--staged] [paths…] Show staged or unstaged unified line diffs
  diff --commit CID [path] Show an accepted commit's line diff
  blame <file>             Show line authors for the accepted file history
  restore [--staged]       Discard worktree edits or unstage selected changes
  update                   Bring the current branch up to accepted chain history
  commit                   Create a local commit from staged changes in this checkout
  branch                   List branches for this checkout
  branch create <name>     Create and switch to a feature branch
  branch fork <name>       Fork the current project into a new project
  rebase <branch>          Replay work onto a branch (--preview, --continue, --abort, --skip, --publish)
  reflog                   List saved revisions for rebase --restore N
  checkout <branch>        Switch to an accepted branch (also updates files)
  log                      Show local commits for this checkout`)
	fmt.Fprintf(out, "\n%s\n", style.heading("COLLABORATE"))
	fmt.Fprintln(out, `  publish                  Submit the oldest local commit for voting
  reviews                  List pending commit and merge reviews
  vote --approve <cid>     Vote on a pending review (or --withdraw)
  merge -m <title> <source> [target]  Propose merging branches`)
	fmt.Fprintf(out, "\n%s\n", style.heading("NETWORK & IDENTITY"))
	fmt.Fprintln(out, `  projects                 List on-chain projects
  info [project]           Show project history and contributor summary
  contributors [project]   Show contributors and voting power
  distribution [action]    View or manage voting-token distribution
  wallet <action>          Create, import, or list encrypted local wallets
  ipfs add <file>          Store a file in IPFS and print its CID
  ipfs cat <cid>           Write an IPFS object to stdout
  version                  Print the CLI version`)
	fmt.Fprintf(out, "\n%s\n", style.heading("GLOBAL OPTIONS"))
	fmt.Fprintln(out, `  --ipfs-api URL           Kubo HTTP RPC base URL
  --chain-rpc URL          Ethereum JSON-RPC URL for reads and transactions
  --from ADDRESS           Wallet address for contract transactions
  --keystore DIR           Encrypted local wallet directory
  --projects DIR           Local project registry directory
  --timeout DURATION       Operation timeout
  --listen ADDRESS         Local web server address
  --web DIR                Web build directory
  --web-origins ORIGINS    IPFS site origins allowed to use this local API`)
	fmt.Fprintf(out, "\n%s\n", style.muted("  Use 'bonafile <command> --help' for options. Set NO_COLOR to disable color."))
	fmt.Fprintf(out, "%s\n", style.muted(border))
}

func splitOrigins(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var origins []string
	for _, origin := range strings.Split(value, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}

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

func runClone(ctx context.Context, service *project.Service, args []string, rpcEndpoint string, client *http.Client, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: bonafile clone <project-name>")
	}
	manifest := os.Getenv("BONAFILE_CONTRACT_DEPLOYMENT")
	if manifest == "" {
		manifest = findLocalDeploymentManifest()
	}
	if manifest == "" {
		return errors.New("contract deployment not configured; set BONAFILE_CONTRACT_DEPLOYMENT to a deployment manifest")
	}
	name := args[0]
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
	_, err = fmt.Fprintln(stdout, style.muted("To seed the checkout, open `bonafile services` from this directory and select the project. Press r to refresh an open menu."))
	return err
}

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

func runIPFS(ctx context.Context, args []string, timeout time.Duration, store *ipfs.Kubo, stdout, stderr io.Writer) error {
	if len(args) != 2 || (args[0] != "add" && args[0] != "cat") {
		fmt.Fprintln(stderr, "Usage: bonafile ipfs add <file> | bonafile ipfs cat <cid>")
		return errors.New("expected an IPFS command and one argument")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if args[0] == "cat" {
		return store.Cat(ctx, args[1], stdout)
	}
	file, err := os.Open(args[1])
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("input must be a regular file")
	}
	cid, err := store.Add(ctx, filepath.Base(args[1]), file)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, cid)
	return err
}

func serve(ctx context.Context, endpoint, address, dataDir, webDir string, allowedOrigins []string, timeout time.Duration, storage *ipfs.Kubo, log io.Writer) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); (ip == nil || !ip.IsLoopback()) && host != "localhost" {
		return errors.New("the local client must listen on a loopback address")
	}
	service, err := project.New(dataDir, storage)
	if err != nil {
		return err
	}
	seeding, err := services.New(services.Options{
		Endpoint: endpoint, ListenAddress: address, Projects: dataDir, Timeout: timeout,
	}, storage, service)
	if err != nil {
		return err
	}
	seedProject := func(ctx context.Context, name string) error {
		_, err := seeding.Toggle(ctx, "project:"+name, true)
		return err
	}
	localNodeInfo := func(ctx context.Context) (localapi.LocalNodeInfo, error) {
		info := localapi.LocalNodeInfo{SeededProjects: []string{}}
		if identity, err := storage.Identity(ctx); err == nil {
			info.NodeID = identity.ID
			info.IPFSOnline = true
			selected, _ := seeding.SelectedProjects()
			for _, name := range selected {
				cids, err := service.SeedCIDs(name)
				if err != nil || len(cids) == 0 {
					continue
				}
				allPinned := true
				for _, cid := range cids {
					pinned, err := storage.IsPinned(ctx, cid)
					if err != nil || !pinned {
						allPinned = false
						break
					}
				}
				if allPinned {
					info.SeededProjects = append(info.SeededProjects, name)
				}
			}
		}
		return info, nil
	}
	var web fs.FS
	if webDir != "" {
		web = os.DirFS(webDir)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           localapi.NewWithNodeServices(service, web, timeout, seedProject, localNodeInfo, seeding.Inspect, allowedOrigins...),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	result := make(chan error, 1)
	fmt.Fprintf(log, "Bonafile listening at http://%s\n", listener.Addr())
	go func() { result <- server.Serve(listener) }()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return errors.Join(err, server.Close())
		}
		return nil
	}
}
