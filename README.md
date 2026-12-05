# Bonafile

Bonafile is a Go client for decentralized project history. It stores snapshots and patches in IPFS and uses the existing Decommit smart-contract interface for shared project history, branches, merges, and voting.

The repository contains the command-line client, the local service used by the web app, the React wallet UI, and the updated Solidity source. Existing on-chain contract and event names remain compatible.

## What it does

- Track local project folders and store immutable snapshots in IPFS.
- Review staged and unstaged changes, create local commits, and keep patch descriptions.
- Publish commits and propose branch merges for token-weighted approval.
- Check out branches into the local working folder while keeping branch indexes and commits under `.patches/`.
- Stream local changes and contract events to the web UI over WebSockets.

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
