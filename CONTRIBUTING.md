# Contributing

Thanks for helping improve Bonafile. Keep changes focused and preserve existing deployed contract interfaces unless a contract migration is part of the change.

## Project structure

- Go CLI and server: `cmd/bonafile` and `src/`
- React client: `src/webapp`
- Solidity sources and compiler setup: `src/contracts`

## Before opening a pull request

- Format Go code with `gofmt`.
- Keep generated output, deployment files, private keys, and local checkout data out of commits.
- Build the affected components and describe the checks you ran.
- Document user-visible CLI or API changes in the README.

The main CI checks can be run locally with:

```sh
go vet ./...
go build -buildvcs=false ./cmd/bonafile
npm --prefix src/webapp ci
npm --prefix src/webapp run build
npm --prefix src/contracts ci
npm --prefix src/contracts run compile
bash -n scripts/start.sh scripts/install.sh scripts/test-local.sh scripts/cleanup.sh
```

Avoid committing `node_modules`, Hardhat artifacts, local deployment records, `.env` files, or `.patches` checkout state. The root `.gitignore` excludes the local-generated files used by this repository.
