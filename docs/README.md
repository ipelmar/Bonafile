# Bonafile technical guide

This guide documents Bonafile's current design, workflows, configuration, and developer tasks. The short project overview and first install steps are in the [main README](../README.md).

## What Bonafile does

Bonafile combines a local, Git-like working tree with a shared project history recorded by smart contracts. File snapshots and patches are stored in IPFS; the contracts record project and branch history, review proposals, votes, merge relationships, and voting-token distribution. The React app reads the shared state through an EVM wallet and uses a local Bonafile API for local checkout operations.

Bonafile is in development. It provides core source-control and review workflows, but it does not implement the complete Git or GitHub feature set. See [current scope and limitations](#current-scope-and-limitations).

## Feature inventory

### Local project workflow

- Create an on-chain project and initialize a local checkout, or initialize a local-only checkout with `init`.
- Clone a project's accepted branch into a directory named for the project.
- Apply nested Git-style `.gitignore` rules to untracked paths. Tracked files remain visible even if a later rule matches them. Ignored directories are skipped during scans.
- Inspect staged and unstaged paths and line diffs; stage and unstage individual paths or all changes.
- Create local commits with titles and descriptions. Amend the latest unpublished commit to combine additional staged changes.
- View local commit history, line blame, and accepted commit diffs.
- Restore staged or unstaged changes, switch between accepted branches, and update the current branch from accepted chain history.
- Resolve update conflicts by choosing local (`ours`), accepted (`theirs`), or deletion results per path.

### Shared collaboration

- Publish local commits as review proposals.
- Replay unpublished commits, resolve conflicts, and recover earlier local revisions from the reflog. Shared rebases require a separate vote.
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

## Repository workflows in the web app and CLI

| Task | Web app | CLI |
| --- | --- | --- |
| Create and share | New project, choose public or private | `create [--private] NAME [FOLDER]` |
| Work locally without publishing | New project → Local checkout only. Reopen from Home → Local checkouts. | `init NAME FOLDER`, `projects --local` |
| Clone to disk | Local version → enter a parent folder, optionally turn on **Seed after cloning**, then Clone checkout. Seeding is off by default. | Run `clone NAME` in the parent directory; pass `--seed` to opt in. |
| Browse a revision | Project tree, file preview, History → commit CID | `snapshot [--commit CID] NAME list` or `show PATH` |
| Read project documentation | Root README panel below the tree | `snapshot NAME readme` prints the Markdown source |
| Download a snapshot | History → Download project ZIP in the revision being viewed | `snapshot NAME zip > project.zip` |
| Inspect accepted history | History, file diff and blame | `snapshot NAME history`, `diff` or `blame PATH` as snapshot actions |
| Inspect pending changes | Development → Pending approvals → Preview changes | `reviews NAME` then `snapshot --proposal CID NAME list` or `show PATH` |
| Stage, unstage, discard | Working tree → Choose files. Select paths before **Discard selected**. The dialog reports the recovery directory. | `stage`, `unstage`, `restore --discard PATH` |
| Return all local commits and staging to the working tree | Working tree → Return local changes to unstaged | `reset-local --confirm` |
| Commit, publish and vote | Working tree and Pending approvals | `commit`, `publish`, `reviews`, `vote` |
| Branch, fork, checkout and sync | Branches panel and Sync dialog | `branch`, `branch create`, `branch fork`, `checkout`, `update` |
| Merge, resolve and rebase | Branches → Request a merge or Rebase | `merge`, `rebase`, `reflog` |
| Inspect or change project seeding | Local version → Seed project or Stop seeding. IPFS availability shows per-object detail. | `services` → select project; **Enter** toggles seeding, **d** inspects it |
| Contributors and distribution | Project team and development distribution panels | `contributors`, `distribution` |

To vote from outside a checkout, use `bonafile vote --project NAME --approve CID` (or `--withdraw`). The reviews list shows the proposal type, proposer, voting weight and stale status. Pass the global `--from ADDRESS` to display your approval.

At each directory, `.gitignore` rules apply to untracked files using Git-style patterns, including negations. A rule does not hide a file already in the current history or staging index. Clone snapshots only contain files tracked by the published history.

The README panel recognizes root files named README.md, README.markdown, README or README.txt in that order, ignoring case. Relative file links open the file preview and relative images use the same revision. Private projects use the unlocked project key. If a newly installed UI feature is missing, check the [upgrade steps](#upgrade-an-existing-installation) and the web build served by your running client.

Snapshot commands work outside a checkout. Use the project or full branch ID. Add `--commit CID` before the project name for an accepted revision or `--proposal CID` for a pending review on the current contract. ZIP and file contents go to standard output. A ZIP contains project files; use Clone for a working directory with Bonafile metadata.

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

The [main README install steps](../README.md#quick-install) install from source on Linux (x86-64 or ARM64). The installer builds the CLI and web app, downloads a pinned Kubo release and verifies its checksum, and configures its provider strategy to announce pinned content only.

After installation, add `~/.local/bin` to `PATH` and run:

```sh
bonafile services
```

The interactive menu manages the Bonafile local app, the published web app, and histories from the local checkout registry. After `bonafile clone`, open `bonafile services` from the same directory, or press **r** to refresh an open menu that uses the same registry. Select the project and press **Enter** to start seeding its history. The Bonafile app serves the UI and its local API at `http://127.0.0.1:8000`. Quit the menu with **q** to leave the selected background services running.

Press **d** on a project or the published web app for per-object pin and local root status. Use **←/→** to page through CIDs and **p** to look for IPFS providers. On a repository page, **IPFS availability → Check availability** shows the same information for its patches.

Seeding a project pins its history objects on this node so peers can request them. Stop seeding releases Bonafile’s pins for the selection. Your local checkout stays on disk, and peers that retained their own copies can still serve them. Objects shared with another selected project may remain pinned.

The local check reads root blocks without fetching them. A missing root can still be fetched from another node. The provider count is the number of distinct remote peers observed during a bounded lookup. It can be partial, and an advertised root does not confirm that all linked blocks can be retrieved.

### Browse CLI commands

Run `bonafile help` in an interactive terminal. Use **↑/↓** to select a command and see its usage and an example. Press **/** to search, then **Enter** to apply the query. Use **Tab** or **1–4** to change categories, and **q** to quit. When output is redirected or piped, help prints a plain command list.

### Upgrade an existing installation

1. Open `bonafile services`. If the **Bonafile** row is on, select it and press **Enter** to stop the local app. Return to the menu and press **q**.
2. In the source checkout you want to install, run `./scripts/install.sh`. Run `hash -r` in Bash to refresh its command lookup.
3. Open `bonafile services` again and start the **Bonafile** row. Reload the browser app at `http://127.0.0.1:8000`.

For a clean app reinstall that keeps the local Hardhat chain and its deployments, use the app cleanup script before installing.

```sh
./scripts/cleanup-app.sh
./scripts/install.sh
```

Run `./scripts/cleanup.sh` for a full reset. It also stops the Bonafile-managed
Hardhat node, which loses its in-memory chain state, and removes generated local
deployment records and their registry pointers. Both scripts preserve project
folders, `.patches`, wallets, and the Kubo repository. Add `--processes-only`
to stop processes without removing installed files or deployment records.

To use a different Kubo API or executable, set `BONAFILE_IPFS_API` or pass `--ipfs-api` before the command. The installer provides Kubo by default; a separately managed Kubo node must use a provider strategy that serves pinned content only for Bonafile's unpin-based bandwidth controls to behave as expected. `./scripts/configure-ipfs.sh` configures the selected local Kubo installation.

## CLI reference

File commands use the Bonafile checkout found in the current directory (or a parent directory). Global flags, when used, must come before the command.

### Create and inspect

```sh
bonafile create <name> [folder]     # local checkout and on-chain project
bonafile init <name> <folder>       # local-only checkout
bonafile clone <project-name>      # download into ./<project-name>, seeding stays off
bonafile clone --seed <project-name>  # download and opt in to seeding
bonafile status
bonafile log
bonafile projects
bonafile info [project-or-branch]
bonafile contributors [project]
```

`create` defaults the folder to the current directory. `init` only creates local state; it does not publish a project to a contract. `clone` downloads the accepted branch into a new subdirectory of the current working directory. Seeding is off by default; use `--seed` to opt in after the download completes.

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

The browser saves the derived project key in the tab's session storage so the project stays unlocked when you refresh.
Use **Lock** in the project navigation to clear that saved key and bring back the password prompt.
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

### Rebase and recovery

In **Project → Branches → Rebase**, select the base and preview the replay order. Start with a clean working tree and index. Finish pending commit reviews and update accepted commits first. A paused rebase can also be resumed from **Development**.

From a feature checkout, run the following commands in order. Pause for review after publishing.

```sh
bonafile rebase --preview main
bonafile rebase main
bonafile rebase --publish
bonafile reviews
# After the branch approves the replacement history
bonafile rebase --continue
```

Selecting the current branch replays only unpublished work onto its latest accepted history. For example, on main, `bonafile rebase main` completes locally without a vote.

Selecting another branch prepares a replacement history from its accepted commits plus the current branch’s accepted patches since the common ancestor. Bonafile replays private local commits last and excludes them from the proposal. The branch’s usual commit proposer can request review. Once a majority approves, the contract switches history automatically. Use `--continue` to sync the proposing checkout. Other clean checkouts can run `bonafile update`. Older contracts require a new deployment for shared rebase reviews.

If two commits change the same path, Bonafile pauses with the new base in the working tree. Run `bonafile rebase --status` to list conflicts. Give one choice per checkout-relative path in a single command.

```sh
bonafile rebase --continue --ours README.md --theirs logo.png --manual src/main.go
```

- `--ours` keeps the new base. `--theirs` takes the replayed version. For `--manual`, edit the file on disk before continuing.
- `--skip` omits the current patch’s changes. A skipped accepted commit retains an empty entry for its author.
- `--abort` restores the pre-rebase checkout and reports the backup path for displaced edits. It cannot withdraw a submitted review or reverse a vote.
- `bonafile reflog` lists previous local revisions. Use `bonafile rebase --restore 1` with the desired entry number. Restoration requires the original patch data, including any referenced IPFS objects, and saves the current revision first.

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
./scripts/test-local.sh  # optionally append your wallet address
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
for script in scripts/*.sh; do bash -n "$script"; done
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

## Recovery and troubleshooting

Start with `bonafile status`, `bonafile diff`, and `bonafile diff --staged`. Stage, unstage, restore, diff, and blame resolve file arguments from the directory where you run the command. The `--all` flag applies to the entire checkout. For update conflicts, use the checkout-relative paths printed in the error.

### Recover discarded files

`bonafile restore --staged path` keeps your working files. `bonafile restore --discard path` replaces working files with their staged versions and prints the location of displaced files. Each discard that changes the checkout gets a separate directory under `.patches/recovery/`. To find a previous copy, run this from the checkout root.

```sh
find .patches/recovery -type f
```

For example, to recover `src/main.go`, replace `discard-123` with the directory from the command output. Compare the files before copying.

```sh
diff -u src/main.go .patches/recovery/discard-123/files/src/main.go
cp -i .patches/recovery/discard-123/files/src/main.go src/main.go
bonafile diff src/main.go
```

These local copies persist until you remove them. They are excluded from project snapshots. A previously absent file has no old bytes to save. This feature covers successful worktree discards made with this version. Keep independent backups of unpublished work.

### Checkout, clone, and update

- **Branch switch blocked** — Check staged and unstaged edits. Commit work you want to keep. Unstaging alone leaves the working edits in place.
- **Missing registry entry** — Run `bonafile status` inside the original checkout to reconnect its intact `.patches` metadata. If you deleted the entire checkout, run `bonafile clone ProjectName` from its parent. This retrieves accepted history only.
- **Destination already exists** — Inspect that directory before continuing. Move it aside or choose another parent. A downloaded ZIP contains project files without the local commit queue.
- **Update conflict** — Run from the checkout root. For example, `bonafile update --ours src/a.go --theirs src/b.go` keeps your copy of the first file and takes the accepted version of the second. Use `--delete` only for paths you intend to remove.
- **Interrupted operation** — Stop further writes and copy the checkout, including `.patches`, to a safe location. If rollback failed, the error identifies a sibling `.bonafile-update-*` directory. Inspect `previous/` for displaced files. After a crash, inspect any remaining staging directory before retrying. Automatic rollback handles returned errors and cannot guarantee recovery from power loss.

### Services and network

- **Old command or unknown API route** — Check `type -a bonafile`. Stop the Bonafile row in `bonafile services`, run `./scripts/install.sh` from the source repository, run `hash -r` in Bash, and start the row again.
- **Missing project or wallet network mismatch** — Check `bonafile projects`, your deployment manifest, and the wallet chain ID. Running `test-local.sh` deploys fresh contracts even on an existing node. To fund an existing local deployment without redeploying, run `node src/contracts/scripts/fund-local-account.js YOUR_ADDRESS` from the source root.
- **History unavailable** — Check the local app and project rows in `bonafile services`. If the node lacks a patch, another peer with that patch can enable seeding. A transaction receipt alone cannot recover missing IPFS content.

### Resolve a branch merge

Request a merge in the branch panel or run `bonafile merge -m "Merge feature" feature main`. Bonafile uses Git’s three-way file merge for supported text files. When edits overlap, the web resolver shows source and target side by side. Expand **Common ancestor** to see the base. Choose **Use target**, **Use source**, **Edit from target**, **Edit from source**, **Write result**, or **Delete path**. Switch between files without losing edits and select **Request review** once every conflict is resolved. Folder choices apply to the entire subtree.

The CLI prints conflicting checkout-relative paths and a lease covering both accepted branch histories. Retry with that exact lease and one choice per conflict, for example:

```sh
bonafile merge -m "Merge feature" --force-with-lease "$lease" --manual src/main.go --theirs assets/logo.png feature main
```

Set `lease` to the value printed by the previous attempt. `--manual` reads the file you edited in the checkout, `--theirs` takes the source version, and `--ours` keeps the target version. The merge produces a proposal for the existing voting workflow. If either history changes before submission, review the new revisions and resolve again.

## Current scope and limitations

- Bonafile is actively developed. Contract upgrades and app protocol changes may require a new deployment; a local deployment is separate from Sepolia and other deployments.
- Shared state is limited to the contract data model and IPFS objects supported by the current app. It does not provide Git-compatible remotes, arbitrary Git object import/export, pull requests against external Git hosts, issue tracking, CI runners, package registries, or hosted account recovery.
- Profile bio and banner edits are stored in the current browser only. They are not yet a portable, decentralized user profile.
- Project checkout and uncommitted work are local to the device. Back up the project directory, especially `.patches`; published project history and local worktree state are distinct.
- IPFS content availability depends on peers that retain and provide the relevant blocks. Turning off a local pin does not guarantee network-wide deletion or immediate disappearance of old provider records.
- The local API is designed to bind to a loopback address. Exposing it through a public interface requires a deliberate, authenticated deployment model.

## License

Bonafile is licensed under MIT; see [`LICENSE`](../LICENSE).


## Optional StorTor project storage

Project creation offers **IPFS (Kubo)** and **StorTor (Bettor and Relaytor)**.
IPFS is the default. For a StorTor project, start a Bettor node and use a StorTor
daemon build with the directory API, then run `stortor start` and choose **StorTor**
on the creation screen. You can also use the CLI:

```bash
bonafile --storage stortor create my-project ./project-folder
bonafile --storage stortor init local-project ./project-folder
```

Bonafile uses the local StorTor socket at
`~/.local/share/stortor/control/stortor.sock` by default. If your daemon uses
another path, set `STORTOR_PATH` to its repository or set
`BONAFILE_STORTOR_SOCKET` to its socket path. `--stortor-socket PATH` overrides
the default for CLI commands and the app launched from Services.

Bonafile-created IPFS project roots use CIDv0. StorTor project roots use CIDv1.
The published base CID tells Bonafile which network to use for that history.
Later patches, forks, and branches keep the parent's backend. Existing IPFS
projects keep working through Kubo. Bonafile's web app seeding and Ethereum RPC
configuration remain independent of project storage. IPFS content transfers
follow normal IPFS networking, including its peer visibility.


### Check and repair project history

Open **Check availability** on a project page to see whether each object is
fully cached, missing some linked blocks, or pinned on this node. Select
**Check remote copies** to look up provider records. StorTor also asks providers
to confirm complete pinned copies. IPFS shows provider advertisements.

Select **Fetch missing history** to download incomplete objects in the accepted
history through the project's storage backend. Completed objects are reused.
The panel shows which objects failed so you can retry when a provider is
reachable. Fetching fills the cache without applying patches, modifying working
files, or adding pins. Use project seeding if you want to retain the objects.
