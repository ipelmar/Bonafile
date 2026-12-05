# Contributing

Thanks for helping improve Bonafile. Keep changes focused and preserve existing deployed contract interfaces unless a contract migration is part of the change.

## Project structure

- Go CLI and server: `cmd/bonafile` and `internal/`
- React client: `internal/webapp`
- Solidity sources and compiler setup: `internal/contracts`

## Before opening a pull request

- Format Go code with `gofmt`.
- Keep generated output, deployment files, private keys, and local checkout data out of commits.
- Build the affected components and describe the checks you ran.
- Document user-visible CLI or API changes in the README.

The main CI checks can be run locally with:

```sh
go vet ./...
go build -buildvcs=false ./cmd/bonafile
npm --prefix internal/webapp ci
npm --prefix internal/webapp run build
npm --prefix internal/contracts ci
npm --prefix internal/contracts run compile
bash -n start.sh install.sh test-local.sh cleanup.sh
```

Avoid committing `node_modules`, Hardhat artifacts, local deployment records, `.env` files, or `.patches` checkout state. The root `.gitignore` excludes the local-generated files used by this repository.
