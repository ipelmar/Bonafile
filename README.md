# Bonafile

![Bonafile project banner](assets/bonafile-banner.png)

[![CI](https://github.com/ipelmar/Bonafile/actions/workflows/ci.yml/badge.svg?branch=dev)](https://github.com/ipelmar/Bonafile/actions/workflows/ci.yml)

Bonafile is an open-source, blockchain-based alternative to GitHub. It uses IPFS for project snapshots and patches, and smart contracts for shared history, branches, merges, and community review. The project is in development; its goal is to make code collaboration more peer-to-peer and resilient to centralized control.

## Features

- Git-like local workflow: stage files, commit with a title and description, inspect history, and switch branches.
- Store project snapshots and patches on IPFS; keep checkout metadata in each project's `.patches/` directory.
- Publish commits and propose branch merges for token-weighted community voting. Voting does not spend tokens.
- Use the React wallet app for on-chain actions, with live updates from the local client.
- Run the web app and client locally, or publish and seed the static app through IPFS.

## Install and run

Supported setup: Linux with Bash, Go 1.25.7+, Node.js and npm, and [Kubo](https://docs.ipfs.tech/install/command-line/) (`ipfs` available on `PATH`). The installer builds the Go CLI and React app; it does not install Kubo.

```sh
git clone https://github.com/ipelmar/Bonafile.git
cd Bonafile
./scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
bonafile services
```

In the services menu, press **Enter** to start or stop the full Bonafile stack. It starts Kubo, the local client, and the web app. Open [http://127.0.0.1:8000](http://127.0.0.1:8000). Press **q** to leave the menu; the services keep running. Add the `PATH` line to your shell profile to use `bonafile` in new terminals.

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
bonafile init MyProject /path/to/project
cd /path/to/project
bonafile status
bonafile stage --all                 # or: bonafile stage src/main.go
bonafile unstage src/main.go
bonafile commit -m "Add feature" --description "Details about the change"
bonafile log
bonafile branch
bonafile checkout feature-branch
```

Download a project into the current directory with `bonafile clone <project-name>`. Start `bonafile services` first so the local client and IPFS are available. Use the wallet app to create on-chain projects, publish commits, vote, and merge branches.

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

For a Sepolia contract deployment, copy `src/contracts/.env.example` to `src/contracts/.env`, set the RPC URL and deployer key, then run `DEPLOYMENT_ID=dev-001 npm --prefix src/contracts run deploy:sepolia`. Keep `.env` and private keys local.

## License

MIT. See [LICENSE](LICENSE).
