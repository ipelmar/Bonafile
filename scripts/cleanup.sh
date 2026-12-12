#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
PREFIX=${PREFIX:-"${HOME}/.local"}
BIN_DIR=${BIN_DIR:-"${PREFIX}/bin"}
DATA_DIR=${DATA_DIR:-"${PREFIX}/share/bonafile"}
CONFIG_HOME=${XDG_CONFIG_HOME:-"${HOME}/.config"}
STATE_HOME=${XDG_STATE_HOME:-"${HOME}/.local/state"}
PROCESS_ONLY=false

if [[ ${1:-} == -h || ${1:-} == --help ]]; then
  cat <<'USAGE'
Usage: ./scripts/cleanup.sh [--processes-only]

Stops Bonafile-managed services and the local test blockchain. By default it
also removes the installed Bonafile executable and bundled web app. Project
checkouts, .patches data, Kubo's repository, and local project registries remain.

Set PREFIX, BIN_DIR, DATA_DIR, XDG_CONFIG_HOME, or XDG_STATE_HOME to match a
custom installation.
USAGE
  exit 0
elif [[ ${1:-} == --processes-only ]]; then
  PROCESS_ONLY=true
elif [[ $# -gt 0 ]]; then
  echo "Unknown option: $1" >&2
  exit 2
fi

is_managed_process() {
  local pid=$1 name=$2
  [[ -r "/proc/${pid}/environ" ]] || return 1
  tr '\0' '\n' <"/proc/${pid}/environ" | grep -Fqx "BONAFILE_MANAGED_PROCESS=${name}"
}

is_target_process() {
  local pid=$1 name=$2 command_line working_directory
  if is_managed_process "$pid" "$name"; then
    return 0
  fi
  # Older local test scripts did not set the managed-process marker. Their PID
  # file plus a Hardhat command running from this repo's contracts directory
  # is enough to identify the local test chain without using broad process-name
  # matching.
  [[ $name == local-chain && -r "/proc/${pid}/cmdline" ]] || return 1
  command_line=$(tr '\0' ' ' <"/proc/${pid}/cmdline")
  [[ $command_line == *"hardhat node"* ]] || return 1
  working_directory=$(readlink -f "/proc/${pid}/cwd" 2>/dev/null || true)
  [[ $working_directory == */src/contracts ]]
}

stop_managed_process() {
  local pid_file=$1 name=$2 pid
  [[ -f "$pid_file" ]] || return 0
  read -r pid <"$pid_file" || pid=
  if [[ ! "$pid" =~ ^[0-9]+$ ]] || (( pid < 2 )); then
    rm -f -- "$pid_file"
    return 0
  fi
  if ! kill -0 "$pid" 2>/dev/null; then
    rm -f -- "$pid_file"
    return 0
  fi
  if ! is_target_process "$pid" "$name"; then
    echo "Leaving PID $pid alone; it is not marked as a Bonafile-managed $name process."
    rm -f -- "$pid_file"
    return 0
  fi

  echo "Stopping Bonafile-managed $name (PID $pid)..."
  kill -TERM "$pid" 2>/dev/null || true
  for _ in $(seq 1 40); do
    if ! kill -0 "$pid" 2>/dev/null || ! is_target_process "$pid" "$name"; then
      rm -f -- "$pid_file"
      return 0
    fi
    sleep 0.2
  done
  echo "Sending SIGKILL to unresponsive Bonafile-managed $name (PID $pid)." >&2
  if is_target_process "$pid" "$name"; then
    kill -KILL "$pid" 2>/dev/null || true
  fi
  rm -f -- "$pid_file"
}

for name in bonafile client ipfs; do
  stop_managed_process "${CONFIG_HOME}/bonafile/processes/${name}.pid" "$name"
done
stop_managed_process "${STATE_HOME}/bonafile/local-chain.pid" local-chain

if [[ $PROCESS_ONLY == true ]]; then
  echo "Bonafile processes stopped. Installation and project data were kept."
  exit 0
fi

rm -f -- "${BIN_DIR}/bonafile" "${ROOT}/bonafile"
rm -f -- "${CONFIG_HOME}/bonafile/ipfs-provide-strategy"
if [[ $(basename -- "$DATA_DIR") != bonafile || "$DATA_DIR" == / || "$DATA_DIR" == "$HOME" ]]; then
  echo "Refusing to remove unexpected installation data path: $DATA_DIR" >&2
  exit 1
fi
rm -rf -- "$DATA_DIR"
rm -f -- "${STATE_HOME}/bonafile/local-chain.log"
rmdir -- "${STATE_HOME}/bonafile" 2>/dev/null || true
rmdir -- "${CONFIG_HOME}/bonafile/processes" 2>/dev/null || true
rmdir -- "${CONFIG_HOME}/bonafile" 2>/dev/null || true

echo "Bonafile processes and installed files removed. Project data and Kubo's repository were kept."
