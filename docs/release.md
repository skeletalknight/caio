# 发布

## 每次发布

1. `make check` 和 `make test` 通过，并在一台 Linux 服务器上运行过 `tests/run.py`。GitHub 上的测试用的是最新的 tmux，本机的可能旧一些：tmux 3.8 改变了按键的处理，只在那里才发现。再运行一次 Windows 的测试：`gh workflow run wsl.yml`，约六分钟。GitHub 不保证 WSL 2 在它的机器上能用，卡住时重新运行。
2. 在 Mac 和 Linux 上各运行一次 `caio speech`，用一段录音试效果。whisper.cpp 或模型换了版本时，更新 `internal/speech/fetch.go` 里的地址和校验和。自动测试用的是替身，不会发现下载地址失效。
3. 改过 `internal/web/door` 或 `internal/seal` 时，在 Safari 里也试一次配对：Chrome 里的自动测试发现不了 Safari 特有的问题，例如它存不住 X25519 的密钥。公开的小网页和用户电脑上的 caio 不会同时更新，所以改协议时，小网页要继续支持以前的版本。
4. 更新页面里的 pdf.js 时，从 `pdfjs-dist` 的 `legacy/build` 取 `pdf.min.mjs` 和 `pdf.worker.min.mjs`，连同 `LICENSE` 放进 `internal/web/app/pdf`。
5. 用真实 CLI 运行 `tests/real.py`，用 `--cli` 可以只测其中几个。CLI 升级过时，更新 `internal/ui/doctor.go` 里验证过的版本。
6. 界面有明显变化时，运行 `scripts/pictures.py` 重拍 README 里的动图（约十分钟），并在 Safari 里看一遍播放是否流畅。
7. 在 `CHANGELOG.md` 里把“未发布”改成版本号和日期。
8. `make release VERSION=v1.0.0`，检查 `dist/release` 里的压缩包能安装和运行。
9. 打标签并推送：`git tag v1.0.0 && git push origin v1.0.0`。GitHub Actions 会重新构建，并创建一个草稿 release，检查后手动发布。
10. 改过 `internal/web/door` 时，更新公开的小网页：`gh workflow run page.yml`。它只能从 `main` 运行，从标签运行会被 GitHub 拒绝，这道限制不要放宽。完成后用 `dist/caio page <目录>` 与线上的文件比较。
11. 在 Mac 和 Linux 上各用 README 里的命令装一次：`curl … | HOME=$(mktemp -d) sh`，不影响正在用的那份。

一个压缩包包含四种系统的程序，因为在 Mac 上添加 Linux 服务器时，要上传对应的那一个。

## 第一次公开之前

- [x] 许可证 Apache-2.0，版权人 skeletalknight（D89）。
- [ ] 由人工确认 `README.md`、`README.zh-CN.md` 和 `docs/spec.md`。徽章在仓库公开后才显示正常。
- [x] 仓库名 `caio`，全称 CLI Agents in One，`go.mod` 里的模块路径与它一致（D88）。建仓库时不要用别的名字。
- [x] 不公开提交历史（D89）。用 `scripts/publish-tree.sh <目录>` 导出一份只有一个提交的仓库，在那里设好公开用的姓名和邮箱再提交。
- [x] 在仓库设置里开启 private vulnerability reporting。
- [x] 在仓库设置的 Pages 里把来源选为 GitHub Actions，运行一次 Page 工作流，并确认地址与 `internal/config/config.go` 里的 `DefaultPage` 一致。**这个地址以后不能再改**：手机的配对属于这个地址，改了所有人都要重新配对。已定为 `https://skeletalknight.github.io/caio`（D88）。同一个账号的所有 Pages 网页算作一个来源，别的网页有漏洞时，也能动用手机里的密钥，所以这个账号下不要再放不可信的网页。账号要开两步验证。
- [x] 仓库先设为私有，等 CI 和发布的工作流都通过，再公开。私有时 README 里的安装命令和 Pages 都用不了。2027-01-01 都已通过，用测试标签打的包在 Mac 和 Linux 上能安装运行。
- [x] 公开之前，把私有仓库里的几个提交合并成一个（D89）。
- [x] 发布 `v0.1.0` 后，在 Mac 和 Linux 上运行 README 里的安装命令。2027-01-02 都装在空的主目录里试过。
- [ ] 有 Homebrew tap 时，把 `dist/release/caio.rb` 放进去。
