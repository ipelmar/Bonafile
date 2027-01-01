// Command bonafile provides local Git-like workflows and hosts the Bonafile web client.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/ipelmar/bonafile/src/config"
	"github.com/ipelmar/bonafile/src/daemon"
	"github.com/ipelmar/bonafile/src/ipfs"
	"github.com/ipelmar/bonafile/src/project"
	"github.com/ipelmar/bonafile/src/services"
	"github.com/ipelmar/bonafile/src/storage"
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
	stortorSocket := os.Getenv("BONAFILE_STORTOR_SOCKET")
	if stortorSocket == "" {
		stortorSocket = storage.DefaultSocket()
	}
	flags.StringVar(&stortorSocket, "stortor-socket", stortorSocket, "StorTor Unix API socket")
	backend := flags.String("storage", "", "backend for new projects (ipfs or stortor)")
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
	showVersion := flags.Bool("version", false, "print the CLI version")
	flags.Usage = func() { printUsage(stderr) }
	if err := flags.Parse(args); err != nil {
		return err
	}
	args = flags.Args()
	if *timeout <= 0 {
		return errors.New("timeout must be positive")
	}
	if *showVersion || (len(args) > 0 && args[0] == "version") {
		_, err := fmt.Fprintf(stdout, "bonafile %s\n", version)
		return err
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		if terminal, ok := stdout.(*os.File); ok && isTerminal(os.Stdin) && isTerminal(terminal) && os.Getenv("TERM") != "dumb" {
			return runHelpBrowser(os.Stdin, stdout)
		}
		printUsage(stdout)
		return nil
	}

	httpClient := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	kubo, err := ipfs.NewKubo(endpoint, httpClient)
	if err != nil {
		return err
	}
	stortorClient, err := storage.New(stortorSocket)
	if err != nil {
		return err
	}
	store := storage.NewRouter(stortorClient, kubo)
	ctx, err = storage.WithBackend(ctx, *backend)
	if err != nil {
		return err
	}
	command, commandArgs := args[0], args[1:]
	if command == "wallet" {
		return runWallet(commandArgs, keystoreDirectory, stdout, stderr)
	}
	if command == "run-client" {
		if len(commandArgs) == 0 {
			return serve(ctx, endpoint, stortorSocket, *listen, *state, *web, splitOrigins(*webOrigins), *timeout, store, stderr)
		}
		return errors.New("invalid run-client arguments")
	}
	if command == "ipfs" {
		return runIPFS(ctx, commandArgs, *timeout, kubo, stdout, stderr)
	}
	if command == "services" {
		registry, err := project.New(*state, store)
		if err != nil {
			return err
		}
		controller, err := services.New(services.Options{
			Endpoint: endpoint, StorTorSocket: stortorSocket, ListenAddress: *listen, Projects: *state,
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
	if command == "settings" {
		return runSettings(service, commandArgs, stdout)
	}
	txSigner, err := prepareTransactionSigner(keystoreDirectory, chainAccount, args, stderr)
	if err != nil {
		return err
	}
	if txSigner != nil {
		chainAccount = txSigner.From
	}

	switch command {
	case "reviews", "vote", "snapshot", "create", "init", "projects", "info", "contributors", "distribution", "clone":
	default:
		if name, _, lookupErr := currentProject(); lookupErr == nil {
			ctx, err = unlockCheckout(ctx, service, name)
		}
	}
	if err != nil {
		return err
	}

	switch command {
	case "snapshot":
		return runSnapshot(ctx, service, commandArgs, chainEndpoint, httpClient, stdout, stderr)
	case "create":
		seed := func(name string) error {
			controller, err := services.New(services.Options{Endpoint: endpoint, StorTorSocket: stortorSocket, Projects: *state, Timeout: *timeout, ListenAddress: *listen}, store, service)
			if err != nil {
				return err
			}
			_, err = controller.Toggle(ctx, "project:"+name, true)
			return err
		}
		return runCreate(ctx, service, commandArgs, chainEndpoint, chainAccount, txSigner, httpClient, stdout, seed)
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
	case "reset-local":
		if len(commandArgs) != 1 || commandArgs[0] != "--confirm" {
			return errors.New("use reset-local --confirm to return all local commits and staging to unstaged changes")
		}
		name, err := attachCurrentCheckout(service)
		if err != nil {
			return err
		}
		return service.ResetLocal(name)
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
		return runReviews(ctx, service, commandArgs, chainEndpoint, chainAccount, httpClient, stdout)
	case "vote":
		return runVote(ctx, commandArgs, chainEndpoint, chainAccount, txSigner, httpClient, stdout, stderr)
	case "merge":
		return runMerge(ctx, service, commandArgs, chainEndpoint, chainAccount, txSigner, httpClient, stdout, stderr)
	case "projects":
		if len(commandArgs) == 1 && commandArgs[0] == "--local" {
			names, err := service.Projects()
			if err != nil {
				return err
			}
			for _, name := range names {
				if _, err = fmt.Fprintln(stdout, name); err != nil {
					return err
				}
			}
			return nil
		}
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
		return runClone(ctx, service, commandArgs, chainEndpoint, httpClient, stdout, func(name string) error {
			controller, err := services.New(services.Options{Endpoint: endpoint, Projects: *state, Timeout: *timeout, ListenAddress: *listen}, store, service)
			if err != nil {
				return err
			}
			_, err = controller.Toggle(ctx, "project:"+name, true)
			return err
		})
	default:
		printUsage(stderr)
		return fmt.Errorf("unknown command %q", command)
	}
}
