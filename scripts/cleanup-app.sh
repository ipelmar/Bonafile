#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)


case "${1:-}" in
  -h|--help)
    cat <<'USAGE'
Usage: ./scripts/cleanup-app.sh [--processes-only]

Stops Bonafile and its managed IPFS process and removes the app installation.
The local Hardhat node, chain data, and deployment records are preserved.
Project checkouts, .patches data, project registries, wallets, and the IPFS
repository are kept. --processes-only keeps the installed files and metadata.
USAGE
    exit 0
    ;;
  ''|--processes-only) ;;
  *) echo "Unknown option: $1" >&2; exit 2 ;;
esac
if (( $# > 1 )); then
  echo "Unexpected argument: $2" >&2
  exit 2
fi

source "$ROOT/scripts/lib/cleanup.sh"
stop_app_processes
if [[ ${1:-} != --processes-only ]]; then
  remove_app_files
fi
echo "Bonafile app processes stopped. The local blockchain was left as-is."
