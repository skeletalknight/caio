#!/bin/sh
# Installs the latest caio, or updates it:
#   curl -fsSL https://raw.githubusercontent.com/skeletalknight/caio/main/install.sh | sh
# A certain version:   ... | sh -s v0.1.0
# Another directory than ~/.local:   ... | PREFIX=/usr/local sh
#
# It downloads a release, compares it with its checksum, and runs the install.sh inside.
set -eu

# Everything is in a function, so that a download that breaks off in the middle does nothing.
main() {
  releases=${CAIO_RELEASES:-https://github.com/skeletalknight/caio/releases}
  case ${1:-latest} in
    latest) from=$releases/latest/download ;;
    v[0-9]*) from=$releases/download/$1 ;;
    *) fail "this is no version: $1" ;;
  esac
  case $releases in https://*) only='=https' ;; *) only='=http,https' ;; esac
  for tool in curl tar awk; do
    command -v "$tool" >/dev/null || fail "$tool is needed to install caio"
  done

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  trap 'exit 1' HUP INT TERM
  curl -fsSL --proto "$only" --retry 2 "$from/SHA256SUMS" -o "$tmp/SHA256SUMS" || fail "there is no such release, or no connection: $from"
  file=$(awk 'NR == 1 { print $2 }' "$tmp/SHA256SUMS")
  case $file in
    */* | *[!A-Za-z0-9._-]*) fail "the list of checksums is not the expected one" ;;
    caio-*.tar.gz) ;;
    *) fail "the list of checksums is not the expected one" ;;
  esac
  echo "Downloading $file"
  curl -fL --proto "$only" --retry 2 --progress-bar "$from/$file" -o "$tmp/$file" || fail "the download has failed"
  sum=$( (sha256sum "$tmp/$file" 2>/dev/null || shasum -a 256 "$tmp/$file") | awk '{ print $1 }')
  [ "$sum" = "$(awk 'NR == 1 { print $1 }' "$tmp/SHA256SUMS")" ] || fail "the download is damaged, nothing was installed"
  tar -xzf "$tmp/$file" -C "$tmp"
  "$tmp/${file%.tar.gz}/install.sh"
}

fail() {
  echo "caio: $1" >&2
  exit 1
}

main "$@"
