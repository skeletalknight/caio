# 参与开发

先读[规范](docs/spec.md)，它描述 caio 应当怎样工作，以及为什么。行为上的改动要与它一致；不一致时，先开 issue 讨论。

## 构建和测试

需要 Go 1.21 或更新版本（会自动下载 `go.mod` 指定的版本）、tmux 3.3 或更新版本、Python 3.9 或更新版本。手机的测试还需要 Node.js 22，其中网页部分需要 Chrome，没有时会跳过。

```sh
make build      # 生成 dist/caio
make install    # 编译并装到 ~/.local，用 PREFIX 换地方
make check      # 检查格式和常见错误
make test       # 运行测试，约一分半钟
tests/run.py preview search    # 只运行名称里含有这些词的
```

测试在 `/tmp` 下各用一个独立的家目录和 tmux 服务，用替身代替 CLI 和 SSH，不会碰到你正在用的会话，也不联网。

如果测试里要接触真实的 CLI 或服务器，用 `tests/real.py` 和 `tests/server.py`。

## 约定

- 修复缺陷时，在 `tests/` 里加一项能重现它的测试，并确认它在修复前会失败。
- 不要猜测 CLI 或 tmux 的行为。行为不确定时先实测，尤其是旧版 tmux，并在注释里写明结论。
- 三家 CLI 的私有格式只在 `internal/claude`、`internal/codex`、`internal/agy` 里处理。
- 代码、日志和注释用英文，界面文案同时提供中文和英文，文档用中文。
- 提交信息遵循 [Conventional Commits](https://www.conventionalcommits.org)。
- 改了界面，附上截图。深色和浅色终端都要看。

## 目录

| 路径 | 内容 |
| --- | --- |
| `cmd/caio` | 命令行 |
| `internal/ui` | 窗口、列表、表单、预览 |
| `internal/host` | 一台机器上的会话 |
| `internal/remote` | 使用另一台机器，直接的或经过别的机器 |
| `internal/web` | 手机网页，界面在 `internal/web/app`，公开的小网页在 `internal/web/door` |
| `internal/seal` | 手机和电脑之间的加密连接 |
| `internal/claude`、`codex`、`agy` | 读取一家 CLI 的记录 |
| `tests` | 端到端测试 |
| `docs/ai` | 调研、实验和决策记录，由 agent 编写 |

## 发布

见 [docs/release.md](docs/release.md)。
