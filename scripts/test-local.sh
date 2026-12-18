#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
CONTRACTS="$ROOT/src/contracts"
if [[ ${1:-} == -h || ${1:-} == --help ]]; then
  echo 'Usage: ./scripts/test-local.sh [wallet-address]'
  echo 'Starts a local Hardhat chain, deploys Bonafile, and optionally funds a wallet.'
  exit 0
fi
RPC_URL=${LOCAL_RPC_URL:-http://127.0.0.1:8545}
if [[ ! "$RPC_URL" =~ ^http://(127\.0\.0\.1|localhost):([0-9]+)$ ]]; then
  echo "LOCAL_RPC_URL must be a local HTTP endpoint such as http://127.0.0.1:8545." >&2
  exit 1
fi
PORT=${BASH_REMATCH[2]}
ACCOUNT=${1:-}
RUNTIME="${XDG_STATE_HOME:-$HOME/.local/state}/bonafile"
LOG="$RUNTIME/local-chain.log"
PID_FILE="$RUNTIME/local-chain.pid"

for command in node npm curl; do
  command -v "$command" >/dev/null || { echo "Required command missing: $command" >&2; exit 1; }
done
mkdir -p "$RUNTIME"

rpc_ready() {
  local response
  response=$(curl --silent --show-error --max-time 2 -H 'Content-Type: application/json' \
    --data '{"jsonrpc":"2.0","method":"eth_chainId","params":[],"id":1}' "$RPC_URL" 2>/dev/null) || return 1
  [[ "$response" == *'"result":"0x7a69"'* ]]
}

if ! rpc_ready; then
  if [[ ! -x "$CONTRACTS/node_modules/.bin/hardhat" ]]; then
    echo "Installing contract development dependencies..."
    npm --prefix "$CONTRACTS" ci
  fi
  echo "Starting local Hardhat blockchain at $RPC_URL..."
  (
    cd "$CONTRACTS"
    BONAFILE_MANAGED_PROCESS=local-chain nohup "$CONTRACTS/node_modules/.bin/hardhat" node --hostname 127.0.0.1 --port "$PORT" >>"$LOG" 2>&1 </dev/null &
    echo $! >"$PID_FILE"
  )
  ready=false
  for _ in $(seq 1 60); do
    if rpc_ready; then ready=true; break; fi
    if [[ -f "$PID_FILE" ]] && ! kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then break; fi
    sleep 1
  done
  if [[ $ready != true ]]; then
    echo "Local blockchain did not start. Log: $LOG" >&2
    tail -n 40 "$LOG" >&2 || true
    exit 1
  fi
else
  echo "Using the existing local Hardhat blockchain at $RPC_URL."
fi

DEPLOYMENT_ID="local-$(date -u +%Y%m%d%H%M%S)"
echo "Deploying Bonafile contracts ($DEPLOYMENT_ID)..."
(cd "$CONTRACTS" && LOCAL_RPC_URL="$RPC_URL" DEPLOYMENT_ID="$DEPLOYMENT_ID" \
  BONAFILE_DEPLOYMENT_OUT="$CONTRACTS/deployments/localhost-${DEPLOYMENT_ID}.json" \
  npx hardhat run scripts/deploy.js --network localhost)
manifest="$CONTRACTS/deployments/localhost-${DEPLOYMENT_ID}.json"
if [[ -d "${XDG_DATA_HOME:-$HOME/.local/share}/bonafile" ]]; then
  install -m 0644 "$manifest" "${XDG_DATA_HOME:-$HOME/.local/share}/bonafile/local-deployment.json"
fi

if [[ -n "$ACCOUNT" ]]; then
  if [[ ! "$ACCOUNT" =~ ^0x[0-9a-fA-F]{40}$ ]]; then
    echo "Optional wallet address must be a 20-byte hex address." >&2
    exit 1
  fi
  funding_result=$(curl --fail --silent --show-error --max-time 5 -H 'Content-Type: application/json' \
    --data "{\"jsonrpc\":\"2.0\",\"method\":\"hardhat_setBalance\",\"params\":[\"$ACCOUNT\",\"0x3635C9ADC5DEA00000\"],\"id\":1}" "$RPC_URL")
  [[ "$funding_result" == *'"result":true'* ]] || { echo "Could not fund wallet: $funding_result" >&2; exit 1; }
  echo "Funded $ACCOUNT with 1000 local test ETH."
fi

echo
echo "Local blockchain is ready on chain ID 31337."
echo "Run: bonafile services"
echo "In the services menu, start Bonafile to open the local app at http://127.0.0.1:8000."
echo "The CLI automatically uses the latest localhost deployment while run inside this checkout."
