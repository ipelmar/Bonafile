# Bonafile

![Bonafile project banner](assets/bonafile-banner.png)

[![CI](https://github.com/ipelmar/Bonafile/actions/workflows/ci.yml/badge.svg?branch=dev)](https://github.com/ipelmar/Bonafile/actions/workflows/ci.yml)

Bonafile is an open-source, blockchain-based alternative to GitHub, built around peer-to-peer collaboration and censorship-resistant project history. Project snapshots and patches live on IPFS, while smart contracts coordinate shared history, branches, merges, and community review. The goal is to make code hosting more open and resilient by removing dependence on a single centralized platform.

Bonafile is still in development. It combines a local Go client, React wallet interface, IPFS storage, and Solidity contracts. Existing deployed contract interfaces remain compatible.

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

Requirements: Linux, Bash, Go 1.25.7+, Node.js 22+, npm, and [Kubo](https://docs.ipfs.tech/install/command-line/). For local contract testing, the test script installs and runs a Hardhat chain.

```sh
./scripts/test-local.sh 0xYourWalletAddress # optional: gives the address 1000 local test ETH
./scripts/install.sh
bonafile services
```

The local chain stays in the background. The installer builds the Go CLI and React app and installs them together under `~/.local`. In `bonafile services`, press Enter to start the Bonafile stack; it starts Kubo, the local API, and the React app, then publishes and pins the app on IPFS. Press `q` to leave the menu while keeping the stack running. Open [http://127.0.0.1:8000](http://127.0.0.1:8000). Press Enter again in the menu to stop the stack. `./scripts/start.sh` remains a shortcut for `./scripts/test-local.sh`.

To stop Bonafile-managed processes and remove the installed CLI and web app before reinstalling, run `./scripts/cleanup.sh`. It preserves project checkouts, `.patches` data, local registries, and Kubo's repository.

On a running local chain, add a chosen amount of test ETH with `node src/contracts/scripts/fund-local-account.js <address> [amount-in-ETH]`.

## CLI

The installer builds and installs the CLI and app:

```sh
./scripts/install.sh
bonafile --help
```

Initialize a local checkout from an existing folder, then work with its changes:

```sh
bonafile init MyProject /home/user/src/my-project
cd /home/user/src/my-project
bonafile status
bonafile stage --all
bonafile commit -m "Add project files" --description "Initial implementation"
bonafile branch
bonafile log
bonafile checkout other-branch
```

To download an existing on-chain project into the current directory, start the Bonafile stack and leave it running, then run:

```sh
bonafile clone MyProject
cd MyProject
bonafile status
```

The CLI reads accepted patches and branch names from the configured contract and stores checkout history in `.patches/`. `status`, `stage`, `unstage`, `commit`, `branch`, `checkout`, and `log` act on the checkout in the current directory, like Git. `branch` lists `main` and feature branches; `checkout <branch>` switches the files in that folder to the selected branch's accepted history and requires a clean worktree. For a non-local deployment, set `BONAFILE_CONTRACT_DEPLOYMENT` to its JSON manifest; set `BONAFILE_CHAIN_RPC` when using a custom Ethereum RPC endpoint.

`init` creates a local checkout and stores its base snapshot in IPFS. Use the wallet web app to create the on-chain project and to publish commits, vote, accept changes, and merge branches. The CLI includes `bonafile ipfs add <file>` and `bonafile ipfs cat <cid>` for direct IPFS access.

### Manage background services

Run the interactive service switch:

```sh
bonafile services
```

Press Enter to start or stop the complete Bonafile stack, `r` to refresh, and `q` to close the menu. Red means stopped; green means running.

The stack starts Kubo, the local API, and the local React app, then publishes and pins the app on IPFS. The menu shows its local address and gateway URL.

When stopped, the stack stops its client, unpins the app from this node, and stops Kubo if Bonafile started it. If Kubo is already running outside Bonafile, the menu leaves that process under its existing manager.

The IPFS-hosted app is static. Each visitor who wants to use local file and checkout features must run their own Bonafile client and allow the exact IPFS site origin. For example, with the printed `https://<CID>.ipfs.dweb.link` gateway URL:

```sh
bonafile --web-origins "https://YOUR_CID.ipfs.dweb.link" services
```

This keeps the local API bound to loopback and only allows the selected site origin. Pass multiple origins as a comma-separated list. The same setting can be supplied through `BONAFILE_WEB_ORIGINS`.

Pass `--projects <directory>` before a command to use a custom checkout registry. `BONAFILE_PROJECTS` can set the same default for the CLI and server. The default registry is stored in the user’s Bonafile configuration directory. Each checkout keeps its metadata and local patch database in its own `.patches/` folder.

## Web app

The React app lives in `src/webapp`. For frontend development, start the Bonafile stack in `bonafile services`, then run:

```sh
npm --prefix src/webapp start
```

The development server proxies `/api/*` to `127.0.0.1:8000`. The Go API publishes successful local changes and watches checkout files; the web app also subscribes to contract events so status, review queues, and commit history update without manual refresh.

## Smart contracts

The Solidity sources, Hardhat compiler setup, and contract package are in `src/contracts`. `RepositoryBranches.sol` and `MergeReview.sol` add branch history and commit or merge reviews while preserving deployed contract interfaces. Reviews count each holder’s full token balance as voting power; votes do not consume tokens, and a majority accepts a review automatically.

Generated compiler artifacts, local chain deployments, credentials, and dependency directories are excluded from version control. Keep private keys and deployment credentials out of the repository.

For a Sepolia deployment, copy `src/contracts/.env.example` to `src/contracts/.env`, set the RPC URL and deployer private key locally, then run `DEPLOYMENT_ID=dev-001 npm --prefix src/contracts run deploy:sepolia`. Never commit the resulting `.env` file or deployment credentials.

## Source layout

```text
cmd/bonafile/         CLI and local server entry point
src/chain/           Ethereum contract read helpers
src/ipfs/            Kubo HTTP RPC adapter
src/daemon/          Background client and Kubo process lifecycle
src/site/            IPFS web app publishing and local pin state
src/localapi/        Browser API and WebSocket event stream
src/patch/           Snapshot, history, and worktree patch format
src/project/         Local checkout, staging, commit, and branch operations
src/services/        Background service orchestration
src/webapp/          React wallet interface
src/contracts/       Solidity source and contract build files
scripts/             Installation, local-chain, and cleanup commands
```

## Build

```sh
go build -buildvcs=false ./cmd/bonafile
npm --prefix src/webapp ci
npm --prefix src/webapp run build
```

The Go client uses the documented [Kubo HTTP RPC API](https://docs.ipfs.tech/reference/kubo/rpc/). The browser wallet signs contract transactions; private keys are never handled by the Go client.

## License

Bonafile is distributed under the MIT License. See [LICENSE](LICENSE).
