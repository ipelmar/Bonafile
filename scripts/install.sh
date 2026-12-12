#!/usr/bin/env bash
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
PREFIX=${PREFIX:-"${HOME}/.local"}
BIN_DIR=${BIN_DIR:-"${PREFIX}/bin"}
DATA_DIR=${DATA_DIR:-"${PREFIX}/share/bonafile"}
KUBO_DIR=${BONAFILE_KUBO_DIR:-"${XDG_DATA_HOME:-${HOME}/.local/share}/bonafile/kubo"}

command -v go >/dev/null 2>&1 || { echo "Go is required to install Bonafile." >&2; exit 1; }
command -v npm >/dev/null 2>&1 || { echo "Node.js and npm are required to build the Bonafile web app." >&2; exit 1; }

echo "Building Bonafile web app..."
manifest=
for candidate in "${ROOT}"/src/contracts/deployments/localhost-local-*.json; do
  [[ -f "$candidate" ]] || continue
  if [[ -z "$manifest" || "$candidate" -nt "$manifest" ]]; then manifest=$candidate; fi
done
if [[ -n "$manifest" ]]; then
  config="${ROOT}/src/contracts/scripts/client-config.js"
  export VITE_CONTRACT_ADDRESS=$(node "$config" "$manifest" address)
  export VITE_CONTRACT_ABI=$(node "$config" "$manifest" abi)
  export VITE_CONTRACT_CHAIN_ID=$(node "$config" "$manifest" chain)
  echo "Using local contract deployment: $manifest"
fi
npm --prefix "${ROOT}/src/webapp" ci
install -m 0600 "${ROOT}/src/webapp/package-lock.json" "${ROOT}/src/webapp/node_modules/.bonafile-package-lock"
npm --prefix "${ROOT}/src/webapp" run build

echo "Building Bonafile CLI..."
cd "${ROOT}"
go build -o "${ROOT}/bonafile" ./cmd/bonafile

install -d "${BIN_DIR}" "${DATA_DIR}/webapp"
install -m 0755 "${ROOT}/bonafile" "${BIN_DIR}/bonafile"
cp -R "${ROOT}/src/webapp/build/." "${DATA_DIR}/webapp/"
if [[ -n "$manifest" ]]; then
  install -m 0644 "$manifest" "${DATA_DIR}/local-deployment.json"
else
  rm -f "${DATA_DIR}/local-deployment.json"
fi

BONAFILE_DATA_DIR="${DATA_DIR}" BONAFILE_KUBO_DIR="${KUBO_DIR}" "${ROOT}/scripts/install-kubo.sh"
BONAFILE_KUBO_DIR="${KUBO_DIR}" BONAFILE_IPFS_BIN="${KUBO_DIR}/ipfs" "${ROOT}/scripts/configure-ipfs.sh"

echo "Installed bonafile to ${BIN_DIR}/bonafile"
echo "Installed web app to ${DATA_DIR}/webapp"
echo "Installed managed Kubo to ${KUBO_DIR}/ipfs"
case ":${PATH}:" in
  *":${BIN_DIR}:"*) ;;
  *) echo "Add ${BIN_DIR} to PATH to run bonafile from any directory." ;;
esac
