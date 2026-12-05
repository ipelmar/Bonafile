# Bonafile

Bonafile is an open-source, blockchain-based alternative to GitHub, built around peer-to-peer collaboration and censorship-resistant project history. Project snapshots and patches live on IPFS, while smart contracts coordinate shared history, branches, merges, and community review. The goal is to make code hosting more open and resilient by removing dependence on a single centralized platform.

Bonafile is still in development. Its current design uses a local Go client and service, a React wallet interface, IPFS storage, and Solidity contracts. The repository contains the client, web app, and contract source; the existing Decommit contract interface is retained where applicable.

## Current features

- Track local project folders and store snapshots and patches in IPFS.
- Stage and unstage selected files, inspect working changes, and create commits with titles and descriptions.
- Work with branches, switch or check out project history into the local folder, and keep local history data in `.patches/`.
- Publish commits and propose branch merges for token-weighted community review. Voting power reflects token balances; voting does not spend tokens.
- Use the browser wallet UI for on-chain actions and receive local file and contract updates over WebSockets.
- Use the Go CLI for local project operations and direct IPFS access.
- Publish and pin the static web app on IPFS, then keep a Kubo node online to seed it to other peers.

## Project goals

Bonafile aims to provide a practical alternative to centralized code-hosting services: familiar project and branch workflows, peer-to-peer content storage, and transparent on-chain coordination. The longer-term goal is to make it easier for contributors to host, review, and collaborate on projects without relying on one company or one platform to control access. Censorship resistance is a design goal; the project is experimental and does not yet guarantee availability or censorship-free operation.

## Quick start

Requirements: Go 1.25.7+, Node.js 22+, npm, and [Kubo](https://docs.ipfs.tech/install/command-line/). A browser wallet is needed for on-chain actions.

```sh
./start.sh
```

The launcher builds the Go server and React app, connects to Kubo at `http://127.0.0.1:5001`, then serves the UI at [http://127.0.0.1:8000](http://127.0.0.1:8000). Set `BONAFILE_IPFS_API` to use another Kubo RPC endpoint. Stop the process with Ctrl+C.

## CLI

Build or install the CLI from the repository root:

```sh
go install ./cmd/bonafile
bonafile --help
```

Initialize a local checkout from an existing folder, then work with its changes:

```sh
bonafile init MyProject /home/user/src/my-project
cd /home/user/src/my-project
bonafile status
bonafile stage --all
bonafile commit -m "Add project files" --description "Initial implementation"
bonafile log
```

The CLI also accepts a project name explicitly, for example `bonafile status MyProject`. It infers the active project from `.patches/HEAD.json` when run inside a checkout. `stage` and `unstage` accept file paths or `--all`.

`init` creates a local checkout and stores its base snapshot in IPFS. Use the wallet web app to create the on-chain project and to publish commits, vote, accept changes, and merge branches. The CLI includes `bonafile ipfs add <file>` and `bonafile ipfs cat <cid>` for direct IPFS access.

### Run the client and seed IPFS in the background

The local Bonafile API can run independently in the background:

```sh
bonafile client start
bonafile client status
bonafile client stop
```

Kubo seeding is a separate switch. Starting it keeps the local IPFS node online, including any content pinned on that node:

```sh
bonafile ipfs seed on
bonafile ipfs seed status
bonafile ipfs seed off
```

Kubo must be installed and available as `ipfs`. On first use, initialize its local repository once with `ipfs init`. Seeding off stops Kubo but leaves pinned content on disk for the next time the node starts.

### Publish and support the web app on IPFS

Build the React app, start Kubo, and publish its static build:

```sh
npm --prefix internal/webapp ci
npm --prefix internal/webapp run build
bonafile ipfs seed on
bonafile web publish
```

The command prints an `ipfs://` CID and a gateway URL. Publishing pins the build locally. Use these commands to check or change whether this node supports the published app:

```sh
bonafile web support status
bonafile web support off
bonafile web support on
```

Keep `bonafile ipfs seed on` running for this node to serve its pinned content to IPFS peers. Turning support off removes this node's pin; it does not remove copies held by other peers.

The IPFS-hosted app is static. Each visitor who wants to use local file and checkout features must run the Bonafile client on their own computer and allow the exact IPFS site origin. For example, with the printed `https://<CID>.ipfs.dweb.link` gateway URL:

```sh
bonafile --web-origins "https://YOUR_CID.ipfs.dweb.link" client start
```

This keeps the local API bound to loopback and only allows the selected site origin. Pass multiple origins as a comma-separated list. The same setting can be supplied through `BONAFILE_WEB_ORIGINS`.

Pass `--projects <directory>` before a command to use a custom checkout registry. `BONAFILE_PROJECTS` can set the same default for the CLI and server. The default registry is stored in the user’s Bonafile configuration directory. Each checkout keeps its metadata and local patch database in its own `.patches/` folder.

## Web app

The React app lives in `internal/webapp`. To run its development server alongside the Go API:

```sh
go run ./cmd/bonafile serve
npm --prefix internal/webapp start
```

The development server proxies `/api/*` to `127.0.0.1:8000`. The Go API publishes successful local changes and watches checkout files; the web app also subscribes to contract events so status, review queues, and commit history update without manual refresh.

## Smart contracts

The Solidity sources, Hardhat compiler setup, and contract package are in `internal/contracts`. `RepositoryBranches.sol` and `MergeReview.sol` add branch history and commit or merge reviews while preserving the existing Decommit contract API. Reviews count each holder’s full token balance as voting power; votes do not consume tokens, and a majority accepts a review automatically.

Generated compiler artifacts, local chain deployments, credentials, and dependency directories are excluded from version control. Keep private keys and deployment credentials out of the repository.

## Source layout

```text
cmd/bonafile/         CLI and local server entry point
internal/ipfs/        Kubo HTTP RPC adapter
internal/daemon/      Background client and Kubo process lifecycle
internal/site/        IPFS web app publishing and local pin state
internal/localapi/    Browser API and WebSocket event stream
internal/patch/       Snapshot, history, and worktree patch format
internal/project/     Local checkout, staging, commit, and branch operations
internal/webapp/      React wallet interface
internal/contracts/   Solidity source and contract build files
```

## Build

```sh
go build -buildvcs=false ./cmd/bonafile
npm --prefix internal/webapp ci
npm --prefix internal/webapp run build
```

The Go client uses the documented [Kubo HTTP RPC API](https://docs.ipfs.tech/reference/kubo/rpc/). The browser wallet signs contract transactions; private keys are never handled by the Go client.

## License

Bonafile is distributed under the MIT License. See [LICENSE](LICENSE).
