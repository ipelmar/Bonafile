#!/usr/bin/env bash
set -euo pipefail

migrate_repository() {
  local output status
  for _ in $(seq 1 50); do
    status=0
    output=$("${IPFS_BIN}" repo migrate 2>&1) || status=$?
    if [[ ${status} -eq 0 ]]; then
      [[ -z "${output}" ]] || printf '%s\n' "${output}"
      return 0
    fi
    if [[ "${output}" == *"repo.lock"* || "${output}" == *"acquire repo lock"* ]]; then
      sleep 0.2
      continue
    fi
    printf '%s\n' "${output}" >&2
    return "${status}"
  done
  echo "Kubo's repo lock did not clear; stop any remaining Kubo process and retry." >&2
  return 1
}

api_reachable() {
  curl --silent --show-error --max-time 1 -X POST "${IPFS_API_URL}/api/v0/id" -o /dev/null 2>/dev/null
}

if [[ -n ${BONAFILE_IPFS_BIN:-} && -x ${BONAFILE_IPFS_BIN} ]]; then
  IPFS_BIN=$BONAFILE_IPFS_BIN
elif [[ -x "${BONAFILE_KUBO_DIR:-${XDG_DATA_HOME:-${HOME}/.local/share}/bonafile/kubo}/ipfs" ]]; then
  IPFS_BIN="${BONAFILE_KUBO_DIR:-${XDG_DATA_HOME:-${HOME}/.local/share}/bonafile/kubo}/ipfs"
elif command -v ipfs >/dev/null 2>&1; then
  IPFS_BIN=$(command -v ipfs)
else
  echo "Kubo was not found; run ./scripts/install.sh to install the Bonafile-managed Kubo version." >&2
  exit 1
fi

IPFS_PATH=${IPFS_PATH:-"${HOME}/.ipfs"}
CONFIG_HOME=${XDG_CONFIG_HOME:-"${HOME}/.config"}
PROCESS_DIR="${CONFIG_HOME}/bonafile/processes"
LOG_PATH="${PROCESS_DIR}/ipfs.log"
PID_PATH="${PROCESS_DIR}/ipfs.pid"
STRATEGY_MARKER="${CONFIG_HOME}/bonafile/ipfs-provide-strategy"

kubo_version=$("${IPFS_BIN}" version --number)
if [[ ! "${kubo_version}" =~ ^([0-9]+)\.([0-9]+) ]]; then
  echo "Could not parse Kubo version: ${kubo_version}" >&2
  exit 1
fi
major=${BASH_REMATCH[1]}
minor=${BASH_REMATCH[2]}
strategy_key=Reprovider.Strategy
if (( major > 0 || minor >= 38 )); then
  strategy_key=Provide.Strategy
fi

if [[ ! -f "${IPFS_PATH}/config" ]]; then
  echo "Initializing Kubo repo at ${IPFS_PATH}..."
  "${IPFS_BIN}" init
fi

if ! command -v curl >/dev/null 2>&1; then
  echo "curl is required to safely check Kubo's API while it starts and stops." >&2
  exit 1
fi
if [[ -n ${BONAFILE_IPFS_API:-} ]]; then
  IPFS_API_URL=${BONAFILE_IPFS_API%/}
else
  api_multiaddr=$("${IPFS_BIN}" config Addresses.API)
  if [[ "${api_multiaddr}" =~ ^/ip4/([^/]+)/tcp/([0-9]+)$ ]]; then
    IPFS_API_URL="http://${BASH_REMATCH[1]}:${BASH_REMATCH[2]}"
  elif [[ "${api_multiaddr}" =~ ^/ip6/([^/]+)/tcp/([0-9]+)$ ]]; then
    IPFS_API_URL="http://[${BASH_REMATCH[1]}]:${BASH_REMATCH[2]}"
  elif [[ "${api_multiaddr}" =~ ^/dns4?/([^/]+)/tcp/([0-9]+)$ ]]; then
    IPFS_API_URL="http://${BASH_REMATCH[1]}:${BASH_REMATCH[2]}"
  else
    echo "Unsupported Kubo API multiaddress: ${api_multiaddr}; set BONAFILE_IPFS_API." >&2
    exit 1
  fi
fi

applied_strategy=$(cat "${STRATEGY_MARKER}" 2>/dev/null || true)
marker_value="${IPFS_PATH}|${kubo_version}|${strategy_key}=pinned"
if [[ "${applied_strategy}" == "${marker_value}" ]]; then
  echo "Kubo already announces pinned content only."
  exit 0
fi

was_running=false
if api_reachable; then
  was_running=true
fi

if [[ "${was_running}" == true ]]; then
  echo "Stopping Kubo to safely update its config and apply the setting..."
  "${IPFS_BIN}" shutdown
  stopped=false
  for _ in $(seq 1 100); do
    if ! api_reachable; then
      stopped=true
      break
    fi
    sleep 0.1
  done
  if [[ "${stopped}" != true ]]; then
    echo "Kubo did not stop after the shutdown request. Restart it manually before seeding projects." >&2
    exit 1
  fi
fi

if (( major > 0 || minor >= 37 )); then
  echo "Checking Kubo repository migrations..."
  migrate_repository
fi

old_strategy=$("${IPFS_BIN}" config "${strategy_key}" 2>/dev/null || true)
old_strategy=$(printf '%s' "${old_strategy}" | tr -d '\r\n "')
if [[ "${old_strategy}" != pinned ]]; then
  set_output=$("${IPFS_BIN}" config "${strategy_key}" pinned 2>&1) || set_status=$?
  if [[ ${set_status:-0} -ne 0 ]]; then
    if [[ "${strategy_key}" == Provide.Strategy && "${set_output}" == *"Provide not found"* ]]; then
      "${IPFS_BIN}" config --json Provide '{"Strategy":"pinned"}'
    else
      echo "Could not configure Kubo: ${set_output}" >&2
      exit 1
    fi
  fi
  echo "Configured Kubo to announce recursively pinned content only."
fi

if [[ "${was_running}" != true ]]; then
  mkdir -p "${CONFIG_HOME}/bonafile"
    printf '%s\n' "${marker_value}" >"${STRATEGY_MARKER}"
  chmod 600 "${STRATEGY_MARKER}"
  echo "Kubo is stopped; the setting will apply when Bonafile starts it."
  exit 0
fi

mkdir -p "${PROCESS_DIR}"
start_log="${PROCESS_DIR}/ipfs-start.log"
for attempt in $(seq 1 50); do
  : >"${start_log}"
  nohup env BONAFILE_MANAGED_PROCESS=ipfs "${IPFS_BIN}" daemon >>"${start_log}" 2>&1 </dev/null &
  ipfs_pid=$!

  for _ in $(seq 1 100); do
    if api_reachable; then
      cat "${start_log}" >>"${LOG_PATH}"
      rm -f -- "${start_log}"
      temporary_pid_path="${PID_PATH}.tmp"
      printf '%s\n' "${ipfs_pid}" >"${temporary_pid_path}"
      chmod 600 "${temporary_pid_path}"
      mv -f -- "${temporary_pid_path}" "${PID_PATH}"
      mkdir -p "${CONFIG_HOME}/bonafile"
      printf '%s\n' "${marker_value}" >"${STRATEGY_MARKER}"
      chmod 600 "${STRATEGY_MARKER}"
      echo "Kubo restarted (PID ${ipfs_pid}); Bonafile can manage it from the services menu."
      exit 0
    fi
    if ! kill -0 "${ipfs_pid}" 2>/dev/null; then
      break
    fi
    sleep 0.1
  done

  if grep -Eq 'repo\.lock|someone else has the lock|acquire repo lock' "${start_log}" && (( attempt < 50 )); then
    sleep 0.2
    continue
  fi
  cat "${start_log}" >>"${LOG_PATH}"
  echo "Kubo exited or failed to become ready while restarting; see ${LOG_PATH}." >&2
  exit 1
done

echo "Kubo's repository lock did not clear; stop any remaining Kubo process and retry." >&2
exit 1
