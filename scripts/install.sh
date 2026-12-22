#!/usr/bin/env bash
# Install show-me from the latest GitHub release.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/steelbrain/show-me/main/scripts/install.sh | bash
#
# Environment:
#   SHOW_ME_INSTALL_DIR  Install directory, defaults to ~/.local/bin
#   SHOW_ME_FORCE=1      Re-download even when show-me is already installed
#   SHOW_ME_VERSION=v1.2 Install a specific tag instead of latest

set -euo pipefail

repo="${SHOW_ME_REPO:-steelbrain/show-me}"
binary_name="show-me"

case "$(uname -s)" in
    Linux) os="linux" ;;
    Darwin) os="macos" ;;
    MINGW*|MSYS*|CYGWIN*) os="windows"; binary_name="show-me.exe" ;;
    *) echo "Unsupported OS: $(uname -s)" >&2; exit 1 ;;
esac

case "$(uname -m)" in
    x86_64|amd64) arch="amd64" ;;
    arm64|aarch64) arch="arm64" ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

asset="${os}-${arch}-show-me.zip"
install_dir="${SHOW_ME_INSTALL_DIR:-${BIN_DIR:-$HOME/.local/bin}}"
bin_path="$install_dir/$binary_name"
force_install="${SHOW_ME_FORCE:-}"

case "$force_install" in
    ""|0|f|F|false|False|FALSE|no|No|NO|off|Off|OFF) force_install="" ;;
    *) force_install=1 ;;
esac

if [ -e "$bin_path" ] && [ -z "$force_install" ]; then
    echo "Found existing binary at $bin_path"
    echo "Set SHOW_ME_FORCE=1 to re-download."
    exit 0
fi

if command -v curl >/dev/null 2>&1; then
    fetch() { curl -fsSL "$1" -o "$2"; }
elif command -v wget >/dev/null 2>&1; then
    fetch() { wget -q -O "$2" "$1"; }
else
    echo "Need either curl or wget to download show-me." >&2
    exit 1
fi

command -v unzip >/dev/null 2>&1 || {
    echo "Required command 'unzip' not found. Install it and re-run." >&2
    exit 1
}

if [ -n "${SHOW_ME_BASE_URL:-}" ]; then
    base_url="${SHOW_ME_BASE_URL%/}"
elif [ -n "${SHOW_ME_VERSION:-}" ]; then
    base_url="https://github.com/${repo}/releases/download/${SHOW_ME_VERSION}"
else
    base_url="https://github.com/${repo}/releases/latest/download"
fi

tmp_dir=$(mktemp -d 2>/dev/null || mktemp -d -t show-me)
staged_path=""
trap 'rm -rf "$tmp_dir"; [ -z "$staged_path" ] || rm -f "$staged_path"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

archive_path="$tmp_dir/$asset"
sums_path="$tmp_dir/SHA256SUMS"
extract_dir="$tmp_dir/extract"

echo "Downloading $asset"
fetch "$base_url/$asset" "$archive_path"

echo "Verifying checksum"
fetch "$base_url/SHA256SUMS" "$sums_path"
expected=$(awk -v f="$asset" '$2==f || $2=="*"f { print $1 }' "$sums_path")
if [ -z "$expected" ]; then
    echo "Could not find $asset in SHA256SUMS." >&2
    exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum "$archive_path" | awk '{print $1}')
elif command -v shasum >/dev/null 2>&1; then
    actual=$(shasum -a 256 "$archive_path" | awk '{print $1}')
else
    echo "Need sha256sum or shasum to verify the download." >&2
    exit 1
fi

if [ "$expected" != "$actual" ]; then
    echo "Checksum mismatch for $asset" >&2
    echo "  expected: $expected" >&2
    echo "  actual:   $actual" >&2
    exit 1
fi

mkdir -p "$extract_dir" "$install_dir"
unzip -q "$archive_path" -d "$extract_dir"

if [ ! -f "$extract_dir/$binary_name" ]; then
    echo "Archive did not contain $binary_name." >&2
    exit 1
fi

# Rename into place instead of overwriting the old binary: Linux refuses to write
# to a running executable, and macOS can kill a signed one changed in place.
staged_path=$(mktemp "$install_dir/.show-me.XXXXXX")
cp "$extract_dir/$binary_name" "$staged_path"
chmod 0755 "$staged_path"

if [ "$os" = "macos" ] && command -v xattr >/dev/null 2>&1; then
    xattr -d com.apple.quarantine "$staged_path" 2>/dev/null || true
fi

mv -f "$staged_path" "$bin_path"
staged_path=""

echo "Installed show-me at $bin_path"

case ":$PATH:" in
    *":$install_dir:"*) ;;
    *)
        echo ""
        echo "Add $install_dir to your PATH to run show-me from anywhere."
        ;;
esac
