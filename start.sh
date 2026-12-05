#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

if [[ -x "$PWD/internal/tools/bin/ipfs" ]]; then
  export PATH="$PWD/internal/tools/bin:$PATH"
fi

if [[ ${1:-} == -h || ${1:-} == --help ]]; then
  echo 'Usage: ./start.sh [-listen ADDRESS] [-projects DIRECTORY] [-timeout DURATION]'
  echo 'Set BONAFILE_IPFS_API to use an existing Kubo RPC endpoint.'
  echo 'Set BONAFILE_CONTRACT_DEPLOYMENT to use a deployment manifest.'
  echo 'Set BONAFILE_PROJECTS to select the local project registry.'
  exit 0
fi

for command in go node npm curl; do
  if ! command -v "$command" >/dev/null; then
    echo "Required command missing: $command" >&2
    exit 1
  fi
done

runtime=$(mktemp -d)
server_pid=
ipfs_pid=
cleanup() {
  if [[ -n $server_pid ]]; then
    kill -TERM "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  if [[ -n $ipfs_pid ]]; then
    kill -TERM "$ipfs_pid" 2>/dev/null || true
    wait "$ipfs_pid" 2>/dev/null || true
  fi
  rm -rf -- "$runtime"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

endpoint=${BONAFILE_IPFS_API:-${DECOMMIT_IPFS_API:-http://127.0.0.1:5001}}
export BONAFILE_IPFS_API=$endpoint
export DECOMMIT_IPFS_API=$endpoint

ipfs_ready() {
  curl --silent --fail --max-time 2 -X POST "${endpoint%/}/api/v0/version" >/dev/null
}

if ! ipfs_ready; then
  if [[ ${endpoint%/} != http://127.0.0.1:5001 ]]; then
    echo "Kubo RPC is unavailable at $endpoint" >&2
    exit 1
  fi
  if ! command -v ipfs >/dev/null; then
    echo 'Install Kubo and make ipfs available on PATH, or set BONAFILE_IPFS_API.' >&2
    exit 1
  fi
  if [[ ! -f ${IPFS_PATH:-$HOME/.ipfs}/config ]]; then
    ipfs init
  fi
  ipfs daemon >"$runtime/ipfs.log" 2>&1 &
  ipfs_pid=$!
  for ((attempt = 0; attempt < 45; attempt++)); do
    if ipfs_ready || ! kill -0 "$ipfs_pid" 2>/dev/null; then
      break
    fi
    sleep 1
  done
  if ! ipfs_ready; then
    cat "$runtime/ipfs.log" >&2
    echo "Kubo did not become ready at $endpoint" >&2
    exit 1
  fi
fi

deployment_registry=
web_flags=()
contract_deployment=${BONAFILE_CONTRACT_DEPLOYMENT:-${DECOMMIT_CONTRACT_DEPLOYMENT:-}}
if [[ -n $contract_deployment ]]; then
  config=internal/contracts/scripts/client-config.js
  REACT_APP_CONTRACT_ADDRESS=$(node "$config" "$contract_deployment" address)
  REACT_APP_CONTRACT_ABI=$(node "$config" "$contract_deployment" abi)
  deployment_registry=$(node "$config" "$contract_deployment" registry)
  REACT_APP_CONTRACT_CHAIN_ID=$(node "$config" "$contract_deployment" chain)
  BUILD_PATH="$runtime/web"
  web_flags=(-web "$BUILD_PATH")
  export REACT_APP_CONTRACT_ADDRESS REACT_APP_CONTRACT_ABI REACT_APP_CONTRACT_CHAIN_ID BUILD_PATH
fi

web=internal/webapp
installed_lock=$web/node_modules/.bonafile-package-lock
if [[ ! -x $web/node_modules/.bin/react-scripts ]] || ! cmp -s "$web/package-lock.json" "$installed_lock"; then
  npm --prefix "$web" ci --no-audit --no-fund
  cp -- "$web/package-lock.json" "$installed_lock"
fi
npm --prefix "$web" run build
go build -buildvcs=false -o "$runtime/bonafile" ./cmd/bonafile

# Keep using existing local records when starting from a migrated checkout.
project_flags=()
if [[ -n $deployment_registry ]]; then
  project_flags=(-projects "internal/deployment-state/$deployment_registry")
fi
"$runtime/bonafile" "${project_flags[@]}" "${web_flags[@]}" "$@" serve &
server_pid=$!
wait "$server_pid"
