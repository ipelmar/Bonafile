# Shared implementation for the two cleanup entry points.
PREFIX=${PREFIX:-"${HOME}/.local"}
BIN_DIR=${BIN_DIR:-"${PREFIX}/bin"}
DATA_DIR=${DATA_DIR:-"${PREFIX}/share/bonafile"}
CONFIG_HOME=${XDG_CONFIG_HOME:-"${HOME}/.config"}
STATE_HOME=${XDG_STATE_HOME:-"${HOME}/.local/state"}
PROCESS_DIR="${CONFIG_HOME}/bonafile/processes"
CHAIN_STATE="${STATE_HOME}/bonafile"

remove_pid_record() {
  local pid_file=$1 expected=$2 current
  [[ -f "$pid_file" ]] || return 0
  current=$(<"$pid_file")
  if [[ $current == "$expected" ]]; then
    rm -f -- "$pid_file"
  fi
}

is_managed_process() {
  local pid=$1 name=$2
  [[ -r "/proc/${pid}/environ" ]] || return 1
  local entry
  while IFS= read -r -d '' entry; do
    [[ $entry != "BONAFILE_MANAGED_PROCESS=${name}" ]] || return 0
  done <"/proc/${pid}/environ" 2>/dev/null
  return 1
}

is_target_process() {
  local pid=$1 name=$2 command_line working_directory
  if [[ $name == local-chain ]]; then
    working_directory=$(readlink -f "/proc/${pid}/cwd" 2>/dev/null || true)
    [[ $working_directory == "$ROOT/src/contracts" ]] || return 1
  fi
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
  return 0
}

stop_managed_process() {
  local pid_file=$1 name=$2 pid
  [[ -f "$pid_file" ]] || return 0
  IFS= read -r pid <"$pid_file" || [[ -n $pid ]] || return 0
  if [[ ! "$pid" =~ ^[1-9][0-9]{0,9}$ ]] || (( pid < 2 )); then
    remove_pid_record "$pid_file" "$pid"
    return 0
  fi
  if ! kill -0 "$pid" 2>/dev/null; then
    remove_pid_record "$pid_file" "$pid"
    return 0
  fi
  if ! is_target_process "$pid" "$name"; then
    echo "Leaving PID $pid alone; it is not marked as a Bonafile-managed $name process."
    remove_pid_record "$pid_file" "$pid"
    return 0
  fi

  stop_process "$pid" "$name"
  remove_pid_record "$pid_file" "$pid"
}

stop_process() {
  local pid=$1 name=$2
  is_target_process "$pid" "$name" || return 0
  echo "Stopping Bonafile-managed $name (PID $pid)..."
  kill -TERM "$pid" 2>/dev/null || true
  for _ in $(seq 1 40); do
    if ! kill -0 "$pid" 2>/dev/null || ! is_target_process "$pid" "$name"; then
      return 0
    fi
    sleep 0.2
  done
  echo "Sending SIGKILL to unresponsive Bonafile-managed $name (PID $pid)." >&2
  if is_target_process "$pid" "$name"; then
    if ! kill -KILL "$pid" 2>/dev/null; then
      if is_target_process "$pid" "$name"; then
        echo "Could not stop $name (PID $pid)." >&2
        return 1
      fi
    fi
  fi
}

stop_app_processes() {
  local name
  for name in bonafile client ipfs; do
    stop_managed_process "${PROCESS_DIR}/${name}.pid" "$name"
  done
}

stop_local_chain() {
  local process pid working_directory command_line
  local -a chain_pids=()
  # Older versions launched Hardhat through npx, whose recorded PID may be
  # gone while its marked Hardhat child is still serving the test network.
  for process in /proc/[0-9]*; do
    [[ -O "$process" ]] || continue
    working_directory=$(readlink -f "$process/cwd" 2>/dev/null || true)
    [[ $working_directory == "$ROOT/src/contracts" ]] || continue
    pid=${process##*/}
    is_managed_process "$pid" local-chain || continue
    command_line=$(tr '\0' ' ' <"$process/cmdline" 2>/dev/null || true)
    [[ $command_line == *"hardhat node"* ]] || continue
    chain_pids+=("$pid")
  done
  stop_managed_process "${CHAIN_STATE}/local-chain.pid" local-chain
  for pid in "${chain_pids[@]}"; do
    stop_process "$pid" local-chain
  done
}

remove_app_files() {
  local name
  if [[ $(basename -- "$DATA_DIR") != bonafile || "$DATA_DIR" == / || "$DATA_DIR" == "$HOME" ]]; then
    echo "Refusing to clean unexpected installation data path: $DATA_DIR" >&2
    return 1
  fi
  rm -f -- "${BIN_DIR}/bonafile" "${ROOT}/bonafile"
  rm -rf -- "${DATA_DIR}/webapp" "${ROOT}/src/webapp/build"
  rm -f -- "${DATA_DIR}/kubo/ipfs" "${DATA_DIR}/kubo/ipfs.new"
  rm -f -- "${CONFIG_HOME}/bonafile/ipfs-provide-strategy"
  rm -f -- "${CONFIG_HOME}/bonafile/web.json" "${CONFIG_HOME}/bonafile/seeding.json"
  for name in bonafile client ipfs; do
    rm -f -- "${PROCESS_DIR}/${name}.log"
  done
  rmdir -- "${DATA_DIR}/kubo" 2>/dev/null || true
}

remove_local_chain_files() {
  local dir
  rm -f -- "${CHAIN_STATE}/local-chain.log" "${DATA_DIR}/local-deployment.json"
  # test-local.sh can install a second copy under XDG_DATA_HOME.
  rm -f -- "${XDG_DATA_HOME:-${HOME}/.local/share}/bonafile/local-deployment.json"
  rm -f -- "${ROOT}"/src/contracts/deployments/localhost-local-*.json
  for dir in "${ROOT}"/src/contracts/ignition/deployments/localhost-local-*; do
    [[ -e "$dir" || -L "$dir" ]] || continue
    rm -rf -- "$dir"
  done
  clear_local_deployment_locators "${ROOT}/src/deployment-state"
  clear_local_deployment_locators "${CONFIG_HOME}/bonafile/deployment-state"
  rmdir -- "$CHAIN_STATE" 2>/dev/null || true
}

clear_local_deployment_locators() {
  local registry=$1 deployment checkout
  for deployment in "$registry"/31337-0x*; do
    [[ -d "$deployment" && ! -L "$deployment" && ${deployment##*/} =~ ^31337-0x[[:xdigit:]]{40}$ ]] || continue
    for checkout in "$deployment"/*; do
      [[ -d "$checkout" && ! -L "$checkout" && -f "$checkout/checkout.json" ]] || continue
      # Only clear the pointer. Older registries can still contain patch data.
      rm -f -- "$checkout/checkout.json"
      rmdir -- "$checkout" 2>/dev/null || true
    done
    rmdir -- "$deployment" 2>/dev/null || true
  done
}
