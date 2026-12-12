# Bonafile

![Bonafile project banner](assets/bonafile-banner.png)

[![CI](https://github.com/ipelmar/Bonafile/actions/workflows/ci.yml/badge.svg?branch=dev)](https://github.com/ipelmar/Bonafile/actions/workflows/ci.yml)

Bonafile is an open-source, blockchain-based alternative to GitHub. It uses IPFS for project snapshots and patches, and smart contracts for shared history, branches, merges, and community review. The project is in development; its goal is to make code collaboration more peer-to-peer and resilient to centralized control.

## Features

- Git-like local workflow: inspect staged and unstaged diffs, stage selected paths, commit with a title and description, restore edits, and switch branches.
- Store project snapshots and patches on IPFS; keep checkout metadata in each project's `.patches/` directory.
- Create and clone projects, create feature branches or forks, publish commits, propose merges, list pending reviews, and cast or withdraw token-weighted votes. Voting does not spend tokens.
- Inspect project contributors and voting power, distribute allocated tokens, and claim pending tokens.
- Use the React wallet app or an encrypted local CLI wallet for on-chain actions, with live updates from the local client.
- Run the local web client independently from IPFS seeding, and choose which project histories or the web app this node keeps available.

## Install and run

Supported setup: Linux with Bash, Go 1.26+, Node.js and npm, `curl`, `tar`, and `sha512sum` (or `shasum`). The installer builds the Go CLI and React app, downloads and verifies Kubo v0.43.2 into `~/.local/share/bonafile/kubo`, then configures its local repo to announce pinned content only. Set `KUBO_VERSION` to choose another Kubo release. Run `./scripts/configure-ipfs.sh` again after changing `IPFS_PATH`.

```sh
git clone https://github.com/ipelmar/Bonafile.git
cd Bonafile
./scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
bonafile services
```

In the services menu, use **↑/↓** and **Enter** to manage the local Bonafile app, seed the web app, or seed individual local project histories. Seeding starts Kubo when needed, and your project selections persist between runs. Bonafile configures its managed Kubo node to announce recursively pinned content only. Turning an item off removes its local pin but keeps its blocks in the local store; it does not delete the project from IPFS. Existing provider records can remain visible until they expire, and peers already connected to this node may still request cached blocks. Starting the Bonafile app builds the web client and serves it locally at [http://127.0.0.1:8000](http://127.0.0.1:8000); this does not automatically seed the web app. Press **q** to leave the menu while selected services keep running. Add the `PATH` line to your shell profile to use `bonafile` in new terminals.

### Local blockchain for development

In a second terminal, start a local Hardhat blockchain and deploy the contracts:

```sh
./scripts/test-local.sh [wallet-address]
```

The optional address receives 1,000 test ETH. The chain runs on `http://127.0.0.1:8545` with chain ID `31337`. Add that network to your wallet to use the local deployment. Run the installer after starting the chain so the web app is built with its deployment details. The chain remains running in the background; `./scripts/start.sh` is an alias for this script.

To stop Bonafile services and the local test chain and remove the installed CLI and web app, run:

```sh
./scripts/cleanup.sh
```

This keeps your project checkouts, `.patches` data, and Kubo repository. Use `./scripts/cleanup.sh --processes-only` to stop processes while keeping the installation.

## CLI

Commands that inspect or change files work on the Bonafile checkout in the current directory:

```sh
bonafile wallet create              # or: bonafile wallet import
bonafile create MyProject /path/to/existing/project
cd /path/to/existing/project
bonafile branch create feature-branch
# edit files in the feature branch
bonafile status
bonafile stage --all                 # or: bonafile stage src/main.go
bonafile unstage src/main.go
bonafile diff                         # unstaged changes
bonafile diff --staged
bonafile restore --staged src/main.go
bonafile restore --discard src/main.go
bonafile commit -m "Add feature" --description "Details about the change"
bonafile log
bonafile branch
bonafile publish
bonafile checkout main
bonafile reviews
bonafile vote --approve <patch-cid>
bonafile merge -m "Merge feature" feature-branch
bonafile reviews
bonafile vote --approve <merge-cid>
bonafile update
bonafile distribution show
bonafile contributors
```

Create an on-chain project with `bonafile create <name> [existing-folder]`; the folder defaults to the current directory. `bonafile init <name> <folder>` only creates a local checkout; it does not create an on-chain project. Download a project into the current directory with `bonafile clone <project-name>`. `bonafile restore --staged <path>` unstages changes; `bonafile restore --discard <path>` restores a worktree path to its staged version. Add `--all` to apply the selected operation to every changed path.

Create an encrypted local wallet with `bonafile wallet create`, import a MetaMask private key with `bonafile wallet import`, or list configured accounts with `bonafile wallet accounts`. The private key is encrypted in Bonafile’s per-user config directory and used to sign transactions locally. Bonafile broadcasts only the signed transaction through the RPC; the RPC does not need to unlock or control the account. Use `--from <address>` to select a wallet when you have more than one. `BONAFILE_KEYSTORE_PASSWORD` is available for scripted environments; an interactive terminal password prompt is used by default.

This works with EVM networks supported by the deployed contract. Set `--chain-rpc <url>` (or `BONAFILE_CHAIN_RPC`) for the network’s ordinary JSON-RPC endpoint. The deployment manifest’s chain ID is checked before signing. For the local test chain, pass the wallet address to `./scripts/test-local.sh <address>` to fund it with test ETH.

`bonafile update` syncs the checked-out branch with its latest accepted history while preserving non-conflicting local edits. For conflicts, choose paths with repeatable `--ours <path>`, `--theirs <path>`, or `--delete <path>` flags and run `update` again. `ours` keeps your local version; `theirs` takes the accepted chain version.

`bonafile projects` lists repositories; `bonafile info [project]` summarizes history and contributors. `bonafile distribution show` displays your voting power, available allocation, pending claim, and round close time. Use `bonafile distribution give <address>=<amount>…`, `bonafile distribution claim`, and `bonafile distribution start` to manage voting-token distribution. Amounts are whole tokens, and recipients must already be project contributors.

Run `bonafile --help` for all commands and flags. `--ipfs-api`, `--chain-rpc`, `--projects`, and `--timeout` are global flags and must come before the command. For another deployment, set `BONAFILE_CONTRACT_DEPLOYMENT` to its deployment JSON file; set `BONAFILE_CHAIN_RPC` for a custom Ethereum RPC endpoint.

## Development

- Go CLI and local API: `cmd/bonafile`, `src/`
- React app: `src/webapp`
- Solidity contracts and Hardhat project: `src/contracts`
- Install, local-chain, and cleanup scripts: `scripts/`

Run the React development server while Bonafile services are running:

```sh
npm --prefix src/webapp start
```

Build the CLI and production web app with:

```sh
go build ./cmd/bonafile
npm --prefix src/webapp ci
npm --prefix src/webapp run build
```

Run the automated checks with:

```sh
go test ./...
go vet ./...
npm --prefix src/webapp test
npm --prefix src/contracts test
```

For a Sepolia contract deployment, copy `src/contracts/.env.example` to `src/contracts/.env`, set the RPC URL and deployer key, then run `DEPLOYMENT_ID=dev-001 npm --prefix src/contracts run deploy:sepolia`. Keep `.env` and private keys local.

## License

MIT. See [LICENSE](LICENSE).
