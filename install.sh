#!/bin/sh
# Otto CLI installer for macOS and Linux.
#   curl -fsSL https://secondbrain.webevolui.com/cli/install.sh | sh
# Options (env): OTTO_VERSION=v0.1.0  OTTO_INSTALL_DIR=/some/bin
set -eu

BASE="${OTTO_DOWNLOAD_BASE:-https://secondbrain.webevolui.com/cli}"

if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  G=$(printf '\033[38;5;122m'); D=$(printf '\033[2m'); B=$(printf '\033[1m'); R=$(printf '\033[31m'); N=$(printf '\033[0m')
else
  G=''; D=''; B=''; R=''; N=''
fi
say() { printf '%s\n' "$*"; }
die() { printf '%s✗%s %s\n' "$R" "$N" "$*" >&2; exit 1; }

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) die "Unsupported system $(uname -s). On Windows use: irm $BASE/install.ps1 | iex" ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) die "Unsupported CPU $(uname -m)" ;;
esac

if command -v curl >/dev/null 2>&1; then get() { curl -fsSL "$1" -o "$2"; }
elif command -v wget >/dev/null 2>&1; then get() { wget -qO "$2" "$1"; }
else die "Needs curl or wget"; fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

ver="${OTTO_VERSION:-}"
if [ -z "$ver" ]; then
  get "$BASE/latest.txt" "$tmp/latest" || die "Cannot reach $BASE"
  ver=$(tr -d ' \r\n' < "$tmp/latest")
fi
asset="otto-$os-$arch"

say ""
say "${G}   ▄▀▀▀▄${N}   ${B}Otto CLI${N} $ver"
say "${G}  █ ● ● █${N}  ${D}installing for $os/$arch${N}"
say "${G}   ▀▄▄▄▀${N}"
say ""

get "$BASE/$ver/$asset" "$tmp/otto" || die "Download failed: $BASE/$ver/$asset"
get "$BASE/$ver/checksums.txt" "$tmp/sums" || die "Download failed: checksums.txt"
want=$(grep "  $asset\$" "$tmp/sums" | cut -d' ' -f1)
if command -v shasum >/dev/null 2>&1; then have=$(shasum -a 256 "$tmp/otto" | cut -d' ' -f1)
else have=$(sha256sum "$tmp/otto" | cut -d' ' -f1); fi
[ -n "$want" ] && [ "$want" = "$have" ] || die "Checksum does not match. Nothing was installed."
chmod 755 "$tmp/otto"
[ "$os" = darwin ] && xattr -d com.apple.quarantine "$tmp/otto" 2>/dev/null || true

# Pick a folder on PATH: an explicit one, /usr/local/bin if writable, else ~/.local/bin.
dir="${OTTO_INSTALL_DIR:-}"
if [ -z "$dir" ]; then
  if [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then dir=/usr/local/bin
  else dir="$HOME/.local/bin"; fi
fi
mkdir -p "$dir"
mv "$tmp/otto" "$dir/otto"
say "${G}✓${N} Installed ${B}$dir/otto${N}"

case ":$PATH:" in
  *":$dir:"*) ;;
  *)
    line="export PATH=\"$dir:\$PATH\""
    case "${SHELL:-}" in
      */zsh) rc="$HOME/.zshrc" ;;
      */bash) if [ "$os" = darwin ]; then rc="$HOME/.bash_profile"; else rc="$HOME/.bashrc"; fi ;;
      *) rc="$HOME/.profile" ;;
    esac
    if [ -n "${OTTO_NO_MODIFY_PATH:-}" ]; then
      say "${D}Add it to your PATH: $line${N}"
    else
      grep -qs "$dir" "$rc" || printf '\n# Otto CLI\n%s\n' "$line" >> "$rc"
      say "${G}✓${N} Added $dir to your PATH in $rc ${D}(open a new terminal, or run: $line)${N}"
    fi
    ;;
esac

say ""
say "Next: ${B}otto login${N}"
say "${D}Docs: https://secondbrain.webevolui.com/cli.html${N}"
