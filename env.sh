# Development environment: a Go toolchain and module cache inside the project, so the host stays clean.
# CAIO_GOPROXY can point at a mirror, for example https://goproxy.cn,direct.
root=$(cd "$(dirname "${BASH_SOURCE[0]:-${(%):-%x}}")" && pwd)
# Without that toolchain, any installed Go from 1.21 on downloads the version named in go.mod.
[ -x "$root/.toolchain/go/bin/go" ] && export PATH="$root/.toolchain/go/bin:$PATH" GOTOOLCHAIN=local
export GOPATH="$root/.toolchain/gopath" GOFLAGS=-modcacherw
export GOPROXY="${CAIO_GOPROXY:-https://proxy.golang.org,direct}"
