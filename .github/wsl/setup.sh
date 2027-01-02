#!/usr/bin/env bash
# Installs what the tests need, and the repository for a user who is not root: setup.sh <owner/repository> <commit>
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
cd "$(mktemp -d)"

apt-get update -qq
apt-get install -y -qq git make curl tmux python3 openssl openssh-client cron lsof procps xz-utils ncurses-bin ca-certificates > /dev/null

get() { # get <address> <sha256>
  curl -fsSL --retry 3 -O "$1" && echo "$2  ${1##*/}" | sha256sum -c --quiet
}

read -r sum file < <(curl -fsSL https://nodejs.org/dist/latest-v24.x/SHASUMS256.txt | grep linux-x64.tar.xz)
get "https://nodejs.org/dist/latest-v24.x/$file" "$sum" && tar -xJf "$file" -C /usr/local --strip-components 1

read -r sum file < <(curl -fsSL 'https://go.dev/dl/?mode=json' | python3 -c "
import json, sys
print(*next((f['sha256'], f['filename']) for r in json.load(sys.stdin) for f in r['files'] if (f['os'], f['arch'], f['kind']) == ('linux', 'amd64', 'archive')))")
get "https://go.dev/dl/$file" "$sum" && tar -xzf "$file" -C /usr/local && ln -s /usr/local/go/bin/* /usr/local/bin/

curl -fsSL --retry 3 -O https://dl.google.com/linux/direct/google-chrome-stable_current_amd64.deb
apt-get install -y -qq ./google-chrome-stable_current_amd64.deb > /dev/null

useradd -m -s /bin/bash tester
su - tester -c "git clone -q https://github.com/$1 caio && cd caio && git checkout -q $2"
tmux -V; go version; node --version; google-chrome --version
