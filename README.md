# Bonafile

![Bonafile — decentralized project history](assets/bonafile-banner.png)

[![CI](https://github.com/ipelmar/Bonafile/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ipelmar/Bonafile/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Bonafile is an open-source, Git-like collaboration tool that keeps shared project history on an EVM blockchain and project files on IPFS. It combines a local command-line client with a browser app for browsing projects and reviewing changes. Bonafile is under active development and is not yet a drop-in replacement for GitHub.


Projects use IPFS by default. Choose **StorTor** under **Project storage** to share
that project's snapshots and patches over Bettor and Relaytor. See the
[optional StorTor setup](docs/README.md#optional-stortor-project-storage).

## Features

- **Git-like local work:** create or clone a project, use `.gitignore` rules to keep generated and private files out, inspect staged and unstaged changes, stage selected files, commit locally, view history, diff changes, blame lines, and switch branches while updating your working files.
- **Shared project history:** publish commits for community review, propose branch merges and rebases, and let project token holders vote. Voting power is read from token balances; voting does not spend tokens. A proposal is accepted automatically when it reaches the contract's approval threshold.
- **Branches and forks:** create feature branches, fork projects, check out accepted branches, and update a local checkout from accepted on-chain history.
- **Password-protected projects:** encrypt project data before publishing it to IPFS and share access with collaborators using a project password.
- **Browser app:** connect an EVM wallet to browse projects, files, branches, commit history, diffs, contributors, pending reviews, and voting distribution.
- **Local IPFS node support:** run the local app and choose which project histories and published web app this node pins and provides to peers.
- **Local wallet option:** create or import an encrypted CLI wallet; transactions are signed locally and sent as signed data through an EVM JSON-RPC endpoint.

More detail, including current limitations and the complete CLI reference, is in the [technical guide](docs/README.md).

## Quick install

The installer builds Bonafile from source and installs the CLI, web app, and managed Kubo node. The CLI targets Linux on x86-64 or ARM64.

You need Git, Go 1.26+, Node.js 22.12+ with npm, Bash, `curl`, `tar`, and `sha512sum` or `shasum`.

```sh
git clone https://github.com/ipelmar/Bonafile.git
cd Bonafile
./scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
bonafile services
```

The services menu starts the local Bonafile app and manages seeding for the web app and individual project histories. The local app is served at [http://127.0.0.1:8000](http://127.0.0.1:8000). To make the `bonafile` command available in future terminals, add the `PATH` line to your shell profile.

Run `bonafile help` in a terminal to browse commands with the arrow keys and search with `/`. If you already have Bonafile installed, follow the [upgrade steps](docs/README.md#upgrade-an-existing-installation) to restart it with the new build.

To use an existing EVM deployment, configure its RPC and deployment manifest as described in the [network and wallet guide](docs/README.md#network-and-wallet-configuration).

## Developer quick start

Install the same prerequisites above, then build and start a local development chain:

```sh
./scripts/test-local.sh  # optionally append your wallet address
./scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
bonafile services
```

The optional address receives 1,000 test ETH on the local chain (chain ID `31337`, RPC `http://127.0.0.1:8545`). The installer builds the app with the new local contract deployment. Start the web app's Vite development server separately with `npm --prefix src/webapp start`.

Run checks before submitting changes:

```sh
go test ./...
go vet ./...
npm --prefix src/webapp test
npm --prefix src/webapp run build
npm --prefix src/contracts test
```

See the [developer guide](docs/README.md#development-and-checks) for architecture, local workflows, configuration, contract deployment, and test details.

See [Recovery and troubleshooting](docs/README.md#recovery-and-troubleshooting) for discarded edits, missing checkouts, and connection issues.

## License

MIT. See [LICENSE](LICENSE).
