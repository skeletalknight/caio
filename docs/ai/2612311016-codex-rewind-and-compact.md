# 实测：Codex 回退与三家的 /compact

2026-12-31，claude 2.1.358，codex 0.180.0，agy 1.6.6。

## Codex 回退会把会话拆成多个文件

在 Codex 里按两次 Esc、选一条旧消息重新编辑时，它不修改原文件，而是新建一个：

| 内容 | 规则 |
| --- | --- |
| 文件名 | `rollout-<时间>-<会话 ID>_<文件 ID>.jsonl`。第一个文件的文件 ID 就是会话 ID，不写后缀 |
| 当前文件 | 只有 `state_5.sqlite` 的 `threads.rollout_path` 说了算 |
| 与旧文件的关系 | 首行的 `history_base` 给出旧文件的 ID 和有效行数的上限；回退到第一条消息之前时没有这个字段 |
| 字段名的陷阱 | `history_base.thread_id` 存的是**文件 ID**，不是会话 ID（Codex 源码 `protocol.rs` 的注释有说明） |

分叉出的会话也用 `history_base` 指向来源，因此两种情况用同一段代码处理（`internal/codex/transcript.go`）。

修复前，内容搜索和交接只读旧文件。用本机 120 个会话核对，5 个受影响：2 个回退过，3 个由它们分叉而来。修复后，交接文档的条数与独立编写的脚本完全一致。

压缩记录（`.jsonl.zst`）暂不支持：Codex 默认不启用，本机和测试服务器上都没有这种文件。

## /compact 不影响识别

三家的命令都是 `/compact`。真实会话中压缩前后各发消息，结果相同：会话 ID 不变，列表里始终只有一行，状态正常变化，压缩前的内容仍可搜索和交接。

## agy 在第一条消息之前没有会话 ID

目录已信任时 agy 报告 `idle`，但 `conversation_id` 为空；等待确认信任目录时报告 `initializing`。caio 原来把前者也当成启动中，已改为直接采用 agy 的状态。
