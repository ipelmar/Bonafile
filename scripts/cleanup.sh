#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)


case "${1:-}" in
  -h|--help)
    cat <<'USAGE'
Usage: ./scripts/cleanup.sh [--processes-only]

Stops Bonafile and its local Hardhat chain. Removes the app installation,
local chain logs, and generated local contract deployments.
Project checkouts, .patches data, wallets, and the IPFS repository are kept.
Local deployment registry pointers are removed. --processes-only keeps the
installed files and metadata.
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
stop_local_chain
if [[ ${1:-} != --processes-only ]]; then
  remove_app_files
  remove_local_chain_files
fi
echo "Bonafile and its managed local blockchain stopped."
