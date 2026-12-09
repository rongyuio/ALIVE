# 提交与交付

提分支、写提交信息、交活之前读这份。

## 一任务一分支

`feat/`、`fix/`、`docs/`、`chore/` 加主题，同一任务复用一条。不强推、不改写历史、不丢别人的改动。

远端的 `main` 有分支保护：必需检查是 `check`（CI 的 job 名，改它等于让保护失效）、禁强推、禁删除、连管理员也绕不过；`v*` 标签另有 ruleset 禁删除禁更新。本地 `pre-push` 钩子是减速带，真正的防线在远端。

## 提交信息

`type: 中文`（feat / fix / docs / refactor / test / chore），不写 `[skip ci]`。

`.githooks/pre-commit` 拦没 gofmt 的 `.go`；`.githooks/commit-msg` 把待提交的信息交给 `tools/commitmsg`（`type: 中文描述`、不带 `[skip ci]`），不限制一次提交的文件数——颗粒度交给工程流程和 review。钩子要装一次：`make hooks`（把 `core.hooksPath` 指到 `.githooks`）。判据只有那一份：钩子、`make commit-msg`、CI 的推送范围校验调的是同一个程序，所以钩子没装不是逃掉的理由。

## 多个 agent 并行时

写作用域不相交，同一文件同一时刻只有一个写者。命令、格式化、代码生成器会绕过冲突检测——集成方必须复核最终 `git diff` 并补跑 `make check`。

## 交付时说清五件事

改了什么；依据哪份一手材料（文件:行 / 技能条目）；证据在哪（日志、截图、`snapshot`）；跑了哪些检查；没跑什么、为什么。

「通过了」要能被别人用同一条命令复现。

## 发版是另一条支路

打 tag、写更新说明、发布 release 不在这一份里，走 [release.md](release.md)。
