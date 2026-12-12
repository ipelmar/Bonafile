#!/usr/bin/env bash
set -euo pipefail

KUBO_VERSION=${KUBO_VERSION:-0.43.2}
DATA_DIR=${BONAFILE_DATA_DIR:-"${XDG_DATA_HOME:-"${HOME}/.local/share"}/bonafile"}
KUBO_DIR=${BONAFILE_KUBO_DIR:-"${DATA_DIR}/kubo"}

if [[ -x "${KUBO_DIR}/ipfs" ]] && [[ $("${KUBO_DIR}/ipfs" version --number 2>/dev/null || true) == "${KUBO_VERSION}" ]]; then
  echo "Kubo ${KUBO_VERSION} is already installed at ${KUBO_DIR}/ipfs"
  exit 0
fi

case "$(uname -s)-$(uname -m)" in
  Linux-x86_64) platform=linux-amd64 ;;
  Linux-aarch64|Linux-arm64) platform=linux-arm64 ;;
  Darwin-x86_64) platform=darwin-amd64 ;;
  Darwin-arm64) platform=darwin-arm64 ;;
  *) echo "No Kubo ${KUBO_VERSION} installer for $(uname -s)/$(uname -m). Install Kubo manually." >&2; exit 1 ;;
esac

command -v curl >/dev/null 2>&1 || { echo "curl is required to download Kubo." >&2; exit 1; }
if command -v sha512sum >/dev/null 2>&1; then
  checksum_method=sha512sum
elif command -v shasum >/dev/null 2>&1; then
  checksum_method=shasum
else
  echo "sha512sum or shasum is required to verify the Kubo download." >&2
  exit 1
fi

archive="kubo_v${KUBO_VERSION}_${platform}.tar.gz"
base_url="https://github.com/ipfs/kubo/releases/download/v${KUBO_VERSION}"
temp_dir=$(mktemp -d)
trap 'rm -rf -- "$temp_dir"' EXIT

echo "Downloading Kubo ${KUBO_VERSION} for ${platform}..."
curl --fail --location --show-error --progress-bar --connect-timeout 20 --max-time 300 "${base_url}/${archive}" -o "${temp_dir}/${archive}"
curl --fail --location --silent --show-error --connect-timeout 20 --max-time 30 "${base_url}/${archive}.sha512" -o "${temp_dir}/${archive}.sha512"
expected=$(awk '{print $1}' "${temp_dir}/${archive}.sha512")
if [[ -z "${expected}" ]]; then
  echo "Kubo checksum file was empty." >&2
  exit 1
fi
if [[ "${checksum_method}" == sha512sum ]]; then
  actual=$(sha512sum "${temp_dir}/${archive}" | awk '{print $1}')
else
  actual=$(shasum -a 512 "${temp_dir}/${archive}" | awk '{print $1}')
fi
if [[ "${actual}" != "${expected}" ]]; then
  echo "Kubo download checksum verification failed." >&2
  exit 1
fi

tar -xzf "${temp_dir}/${archive}" -C "${temp_dir}"
[[ -x "${temp_dir}/kubo/ipfs" ]] || { echo "Kubo archive did not contain the ipfs executable." >&2; exit 1; }
installed_version=$("${temp_dir}/kubo/ipfs" version --number)
[[ "${installed_version}" == "${KUBO_VERSION}" ]] || { echo "Expected Kubo ${KUBO_VERSION}, got ${installed_version}." >&2; exit 1; }

install -d "${KUBO_DIR}"
install -m 0755 "${temp_dir}/kubo/ipfs" "${KUBO_DIR}/ipfs.new"
mv -f -- "${KUBO_DIR}/ipfs.new" "${KUBO_DIR}/ipfs"
echo "Installed Kubo ${KUBO_VERSION} at ${KUBO_DIR}/ipfs"
