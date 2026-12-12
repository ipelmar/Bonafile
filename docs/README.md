# Bonafile technical guide

This guide documents Bonafile's current design, workflows, configuration, and developer tasks. The short project overview and first install steps are in the [main README](../README.md).

## What Bonafile does

Bonafile combines a local, Git-like working tree with a shared project history recorded by smart contracts. File snapshots and patches are stored in IPFS; the contracts record project and branch history, review proposals, votes, merge relationships, and voting-token distribution. The React app reads the shared state through an EVM wallet and uses a local Bonafile API for local checkout operations.

Bonafile is in development. It provides core source-control and review workflows, but it does not implement the complete Git or GitHub feature set. See [current scope and limitations](#current-scope-and-limitations).

## Feature inventory

### Local project workflow

- Create an on-chain project and initialize a local checkout, or initialize a local-only checkout with `init`.
- Clone a project's accepted branch into a directory named for the project.
- Inspect staged and unstaged paths and line diffs; stage and unstage individual paths or all changes.
- Create local commits with titles and descriptions. Amend the latest unpublished commit to combine additional staged changes.
- View local commit history, line blame, and accepted commit diffs.
- Restore staged or unstaged changes, switch between accepted branches, and update the current branch from accepted chain history.
- Resolve update conflicts by choosing local (`ours`), accepted (`theirs`), or deletion results per path.

### Shared collaboration

- Publish local commits as review proposals.
- Create and fork branches, then propose a merge from a source branch into a target branch.
- Browse pending commit and merge reviews and vote to approve or withdraw a vote.
- Voting power comes from a contributor's project token balance; votes do not consume the tokens. The contracts accept a proposal automatically when the required approval threshold is reached.
- Inspect project contributors and balances, allocate voting tokens, start distribution rounds, and claim pending distributions.

### Web app and local node

- Browse projects, repository files, branches, commit history, commit descriptions, and file changes.
- Inspect per-commit file lists, line diffs, and blame; preview a selected commit's project state.
- Review and vote on pending proposals, inspect contributors and token distribution, and manage branches from the browser UI.
- View and edit a profile bio and banner in the browser. Profile customizations are stored in that browser's local storage; they are not currently published as shared on-chain identity data.
- Run the local app, publish and seed the web app, and independently select project histories to seed through the CLI services menu.
- Pinning controls whether this Kubo node provides selected content. Turning seeding off removes the pin; it does not intentionally delete the stored IPFS blocks or erase the project from the network.

## Repository layout

| Path | Responsibility |
| --- | --- |
| `cmd/bonafile/` | CLI entry point, command handlers, wallet and terminal UI |
| `src/project/` | Local checkout, staging, commits, branch switching, update and merge preparation |
| `src/patch/` | Snapshot/delta storage, history traversal, diff and blame calculations |
| `src/chain/` | EVM JSON-RPC reads, transaction construction/signing, and contract calls |
| `src/ipfs/` | Kubo HTTP RPC integration for adding, reading, pinning and unpinning content |
| `src/localapi/` | Loopback-only HTTP API, browser events, static app routing, and checkout operations |
| `src/services/`, `src/site/`, `src/daemon/` | Background process control, seeding selection, web-app publication, and service lifecycle |
| `src/webapp/` | React browser app, Vite build, styles, and frontend tests |
| `src/contracts/` | Solidity contracts, Hardhat config, deployment scripts, and contract tests |
| `scripts/` | Install, Kubo setup, local-chain, startup, and cleanup scripts |

### Data locations

- A checkout's source-of-truth local metadata is in its working directory's `.patches/` folder. It holds the active branch pointer, per-branch history, staged index, local commits, and cached patch data. Keep this folder with the project; deleting it removes the local workflow state.
- Bonafile's per-user config and daemon state are stored under the operating system's user config/state directories. They include encrypted CLI wallets, local project registry links, service process records, and seeding selections.
- Kubo keeps IPFS blocks and repository data in its own repository. Bonafile's install script places the Kubo executable under the Bonafile data directory; it does not place IPFS blocks in the project checkout.
- Smart-contract deployment manifests are generated under `src/contracts/deployments/` for development. The installer copies the selected local deployment manifest into Bonafile's installed data directory for the browser app and CLI.

## User installation and service operation

The [main README install steps](../README.md#quick-install) install from source on Linux or macOS (x86-64 or ARM64). The installer builds the CLI and web app, downloads a pinned Kubo release and verifies its checksum, and configures its provider strategy to announce pinned content only.

After installation, add `~/.local/bin` to `PATH` and run:

```sh
bonafile services
```

The interactive menu manages the Bonafile local app, the published web app, and discovered local or on-chain project histories. Select an item with the arrow keys and press Enter to toggle it. The Bonafile app serves the UI and its local API at `http://127.0.0.1:8000`; seeding web files or project history is an independent choice. Quit the menu with `q`; selected background services continue running.

To stop managed processes and remove the installed CLI and web build:

```sh
./scripts/cleanup.sh
```

This keeps project checkouts, `.patches` metadata, and the Kubo repository. Use `./scripts/cleanup.sh --processes-only` to stop services while retaining the installation.

To use a different Kubo API or executable, set `BONAFILE_IPFS_API` or pass `--ipfs-api` before the command. The installer provides Kubo by default; a separately managed Kubo node must use a provider strategy that serves pinned content only for Bonafile's unpin-based bandwidth controls to behave as expected. `./scripts/configure-ipfs.sh` configures the selected local Kubo installation.

## CLI reference

File commands use the Bonafile checkout found in the current directory (or a parent directory). Global flags, when used, must come before the command.

### Create and inspect

```sh
bonafile create <name> [folder]     # local checkout and on-chain project
bonafile init <name> <folder>       # local-only checkout
bonafile clone <project-name>      # download into ./<project-name>
bonafile status
bonafile log
bonafile projects
bonafile info [project-or-branch]
bonafile contributors [project]
```

`create` defaults the folder to the current directory. `init` only creates local state; it does not publish a project to a contract. `clone` downloads the accepted branch into a new subdirectory of the current working directory.

### Stage, commit, compare, and restore

```sh
bonafile stage --all                 # or: bonafile stage path/to/file
bonafile unstage --all               # or: bonafile unstage path/to/file
bonafile status
bonafile diff                        # unstaged line diff
bonafile diff --staged
bonafile diff --commit <CID> [path]
bonafile blame path/to/file
bonafile commit -m "Title" --description "Longer details"
bonafile commit --amend -m "Updated title"
bonafile restore --staged path/to/file
bonafile restore --discard path/to/file
```

Local commits are not automatically published. `publish` submits the oldest unpublished commit for review. The `--amend` option combines newly staged changes with the latest unpublished commit.

### Password protected projects

In **New project**, select **Private project** and enter a strong shared password.
You can also run `bonafile create --private <name> [folder]`. Share the project
link or opaque project ID and the password with collaborators. The web app
asks for the password when opening the project. The CLI prompts in the terminal
and accepts `BONAFILE_PROJECT_PASSWORD` for noninteractive use. To download to a
working directory, run `bonafile clone <opaque-project-id>`.

Private project and branch IDs point to encrypted display names. Patch
manifests, file names, contents, and commit metadata are encrypted with
AES-256-GCM before IPFS upload. A salted Argon2id derivation turns the shared
password into a project key. Private forks use the same password as their
source. The chain still exposes project IDs, CIDs, branch relationships, votes,
and activity.

The browser keeps the unlocked key in memory until the tab reloads or closes.
Working files, local patches, and exported ZIPs contain plaintext. Anyone with
the password can keep a copy. There is no password recovery. Each file in a
private patch can be up to 256 MiB, subject to existing limits for text patches
and manifests. Existing public histories stay public.

### Branch and review workflow

```sh
bonafile branch
bonafile branch create feature-name
bonafile branch fork NewProject
bonafile checkout main
bonafile checkout feature-name
bonafile update
bonafile publish
bonafile reviews [project-or-branch]
bonafile vote --approve <CID>
bonafile vote --withdraw <CID>
bonafile merge -m "Merge feature" <source-branch> [target-branch]
```

`checkout` updates files in the existing workspace and refuses to switch with staged or unstaged edits. Commit or restore those changes first. `update` brings the current branch up to the latest accepted contract history. For a conflict, rerun it with one or more `--ours <path>`, `--theirs <path>`, or `--delete <path>` choices. `ours` preserves the local version; `theirs` accepts the chain version.

`publish` and `merge` create proposals; contributors with project voting power review them. `vote --withdraw` removes the caller's active approval when the proposal is still pending. Proposals that reach the contract's required approvals are accepted automatically.

### Wallet and token distribution

```sh
bonafile wallet create
bonafile wallet import
bonafile wallet accounts
bonafile distribution show [project]
bonafile distribution give <address=amount>…
bonafile distribution start
bonafile distribution claim
```

The CLI encrypts imported or generated keys in its per-user keystore and signs transactions locally. The configured RPC receives signed transactions; it does not receive the private key or need to unlock the account. `--from <address>` selects a configured account. Distribution amounts are whole tokens, and contract eligibility rules apply.

### IPFS and help

```sh
bonafile ipfs add <file>
bonafile ipfs cat <cid>
bonafile version
bonafile --help
```

Run `bonafile <command> --help` for command-specific flags.

## Network and wallet configuration

Bonafile targets an EVM deployment with a compatible contract ABI and a Kubo-compatible IPFS HTTP RPC. Its deployment manifest provides a contract address, chain ID, and ABI. The current deployment scripts define Sepolia (`11155111`) and local Hardhat (`31337`) networks.

### Global flags

| Flag | Purpose | Related environment variable |
| --- | --- | --- |
| `--ipfs-api URL` | Kubo HTTP RPC endpoint; defaults to `http://127.0.0.1:5001` | `BONAFILE_IPFS_API` |
| `--chain-rpc URL` | EVM JSON-RPC endpoint for contract reads and transactions | `BONAFILE_CHAIN_RPC` |
| `--from ADDRESS` | Select a configured CLI account | `BONAFILE_FROM` |
| `--keystore DIR` | Encrypted wallet directory | `BONAFILE_KEYSTORE` |
| `--projects DIR` | Local project registry directory | `BONAFILE_PROJECTS` |
| `--timeout DURATION` | Operation deadline; defaults to five minutes | — |
| `--listen ADDRESS` | Local app address; defaults to `127.0.0.1:8000` | — |
| `--web DIR` | Built web app directory | `BONAFILE_WEB_DIR` |
| `--web-origins ORIGINS` | Comma-separated origins allowed to access the local API | `BONAFILE_WEB_ORIGINS` |

Set `BONAFILE_CONTRACT_DEPLOYMENT` to a deployment JSON file when running against a deployment that is not auto-detected from the repository. The manifest's chain ID is checked before transactions are signed. Set `BONAFILE_KEYSTORE_PASSWORD` for scripted environments; interactive use prompts for the password.

Example:

```sh
export BONAFILE_CHAIN_RPC=https://your-evm-rpc.example
export BONAFILE_CONTRACT_DEPLOYMENT=/path/to/deployment.json
bonafile projects
```

The browser app reads its contract address, ABI, and chain ID at build time. When `scripts/install.sh` finds a local deployment manifest, it passes these values into the Vite build. For a custom deployment, build with `VITE_CONTRACT_ADDRESS`, `VITE_CONTRACT_ABI`, and `VITE_CONTRACT_CHAIN_ID` set from that manifest.

## Development and checks

### Local contract network

Start the Hardhat local node, deploy the current contracts, and optionally fund a wallet:

```sh
./scripts/test-local.sh [0xYourWalletAddress]
```

The script starts or reuses `http://127.0.0.1:8545`, deploys a fresh local contract deployment, and writes a manifest under `src/contracts/deployments/`. An optional address receives 1,000 local test ETH. Add a wallet network with chain ID `31337` and RPC `http://127.0.0.1:8545`. Run `./scripts/install.sh` after starting the local chain to build the browser app with that deployment.

The chain runs in the background. `./scripts/start.sh` is an alias for `test-local.sh`. `./scripts/cleanup.sh` stops the Bonafile-managed local test chain along with Bonafile services.

### Build and test

```sh
go build ./cmd/bonafile
go test ./...
go vet ./...

npm --prefix src/webapp ci
npm --prefix src/webapp test
npm --prefix src/webapp run build

npm --prefix src/contracts ci
npm --prefix src/contracts test
npm --prefix src/contracts run compile
bash -n scripts/*.sh
```

The web app's local development server runs at `http://127.0.0.1:5173` and proxies `/api` to the default local API at `http://127.0.0.1:8000`:

```sh
bonafile services
npm --prefix src/webapp start
```

### Sepolia deployment

1. Install contract dependencies with `npm --prefix src/contracts ci`.
2. Copy `src/contracts/.env.example` to `src/contracts/.env`.
3. Set `SEPOLIA_RPC_URL` and `SEPOLIA_PRIVATE_KEY` in that local file. Do not commit `.env` or expose deployer keys.
4. Deploy with a unique release label:

   ```sh
   DEPLOYMENT_ID=dev-001 npm --prefix src/contracts run deploy:sepolia
   ```

The deployment script writes a JSON manifest under `src/contracts/deployments/` containing the deployed address, chain ID, and ABI. Configure the CLI with `BONAFILE_CONTRACT_DEPLOYMENT` and `BONAFILE_CHAIN_RPC`. Rebuild the browser app with the matching manifest values before serving or publishing it.

## Current scope and limitations

- Bonafile is actively developed. Contract upgrades and app protocol changes may require a new deployment; a local deployment is separate from Sepolia and other deployments.
- Shared state is limited to the contract data model and IPFS objects supported by the current app. It does not provide Git-compatible remotes, arbitrary Git object import/export, pull requests against external Git hosts, issue tracking, CI runners, package registries, or hosted account recovery.
- Profile bio and banner edits are stored in the current browser only. They are not yet a portable, decentralized user profile.
- Project checkout and uncommitted work are local to the device. Back up the project directory, especially `.patches`; published project history and local worktree state are distinct.
- IPFS content availability depends on peers that retain and provide the relevant blocks. Turning off a local pin does not guarantee network-wide deletion or immediate disappearance of old provider records.
- The local API is designed to bind to a loopback address. Exposing it through a public interface requires a deliberate, authenticated deployment model.

## License

Bonafile is licensed under MIT; see [`LICENSE`](../LICENSE).
