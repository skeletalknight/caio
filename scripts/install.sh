#!/bin/sh
# Installs caio from an unpacked release: ./install.sh [directory], by default ~/.local
set -eu
here=$(cd "$(dirname "$0")" && pwd)
prefix=${1:-${PREFIX:-$HOME/.local}}
system=$(uname -s | tr '[:upper:]' '[:lower:]')
case $(uname -m) in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) echo "caio: there is no build for $(uname -m)" >&2; exit 1 ;;
esac
[ -f "$here/caio-$system-$arch" ] || { echo "caio: there is no build for $system" >&2; exit 1; }
if [ "$system" = darwin ] && xattr -p com.apple.quarantine "$here/caio-$system-$arch" >/dev/null 2>&1; then
  echo "caio: macOS does not run programs that a browser has downloaded unless they are signed, and caio is not." >&2
  echo "Use the command for installing in the README, or remove the mark first: xattr -dr com.apple.quarantine '$here'" >&2
  exit 1
fi

mkdir -p "$prefix/lib/caio" "$prefix/bin"
# The programs for other systems are uploaded to servers when one is added. A running caio keeps its old file.
for file in "$here"/caio-*-*; do
  cp "$file" "$prefix/lib/caio/.new" && chmod 755 "$prefix/lib/caio/.new" && mv "$prefix/lib/caio/.new" "$prefix/lib/caio/${file##*/}"
done
cp "$here/caio-$system-$arch" "$prefix/lib/caio/.new" && chmod 755 "$prefix/lib/caio/.new" && mv "$prefix/lib/caio/.new" "$prefix/lib/caio/caio"
ln -sf "$prefix/lib/caio/caio" "$prefix/bin/caio"
echo "Installed $prefix/bin/caio $("$prefix/bin/caio" version)"

if ! command -v tmux >/dev/null; then
  if [ "$system" = darwin ]; then how="brew install tmux"; elif command -v apt-get >/dev/null; then how="sudo apt install tmux"; else how="https://github.com/tmux/tmux/wiki/Installing"; fi
  echo "caio needs tmux 3.3 or newer: $how"
fi
case ":$PATH:" in *":$prefix/bin:"*) ;; *) echo "Add $prefix/bin to your PATH to run it as caio." ;; esac
