#!/usr/bin/env bash
# Packs dist/release/caio-<version>.tar.gz from the builds in dist. Run it with "make release VERSION=v1.0.0".
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1#v}
name=caio-$version out=dist/release
rm -rf "$out" && mkdir -p "$out/$name"
cp dist/caio-{darwin,linux}-{amd64,arm64} LICENSE NOTICE README.md README.zh-CN.md CHANGELOG.md "$out/$name/"
cp scripts/install.sh "$out/$name/"

# The licences of everything the programs contain, which is not everything go.mod names. Some modules contain code of others
# in turn, such as SQLite, and have a file for each.
. ./env.sh
go version -m dist/caio-linux-amd64 dist/caio-darwin-arm64 | awk '$1 == "dep" { print $2 }' | sort -u | while read -r module; do
  dir=$(go list -m -f '{{.Dir}}' "$module")
  files=$(find "$dir" -maxdepth 1 -type f \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' -o -iname 'patents*' \) | sort)
  [ -n "$files" ] || { echo "$module has no licence file" >&2; exit 1; }
  while read -r file; do
    title="$module: ${file##*/}"
    printf '%s\n%s\n\n' "$title" "$(printf '%*s' "${#title}" '' | tr ' ' '-')"
    cat "$file"
    printf '\n\n'
  done <<< "$files"
done > "$out/$name/THIRD_PARTY_LICENSES"
{ printf 'Go\n--\n\n'; cat "$(go env GOROOT)/LICENSE"; } >> "$out/$name/THIRD_PARTY_LICENSES"
{ printf '\npdf.js\n------\n\n'; cat internal/web/app/pdf/LICENSE internal/web/app/pdf/cmaps/LICENSE; } >> "$out/$name/THIRD_PARTY_LICENSES"

COPYFILE_DISABLE=1 tar -C "$out" -czf "$out/$name.tar.gz" "$name"
rm -rf "${out:?}/$name"
sum=$(cd "$out" && { sha256sum "$name.tar.gz" 2>/dev/null || shasum -a 256 "$name.tar.gz"; })
echo "$sum" > "$out/SHA256SUMS"

module=$(head -1 go.mod | cut -d' ' -f2)
cat > "$out/caio.rb" <<RUBY
class Caio < Formula
  desc "One terminal window for all Claude Code, Codex and Antigravity CLI sessions"
  homepage "https://$module"
  url "https://$module/releases/download/v$version/$name.tar.gz"
  sha256 "${sum%% *}"
  license "Apache-2.0"

  depends_on "tmux"

  def install
    system "./install.sh", prefix
    doc.install "README.md", "README.zh-CN.md", "NOTICE", "THIRD_PARTY_LICENSES"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/caio version")
  end
end
RUBY
ls -lh "$out"
