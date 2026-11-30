# 发版与发布

打 tag、写更新说明、发布 release 之前读这份。

## 说明只有一份：`CHANGELOG.md` 里 `## <版本号>` 那一节

这一节同时进 manifest 和 release 页：客户端的「检查更新」窗口显示的说明、GitHub release 页的正文，都是它。

`mygo build` 读 `CHANGELOG.md`（`updates.changelog` 的默认值），把这一节写进 `update-windows-amd64.json`。文件在、这一节不在，构建直接失败。

所以别在 release 页上手改正文。改了这一版，下一版又回到自动生成的 PR 标题列表；而且客户端更新窗口读的是 manifest，不是 release 页，手改的东西用户在更新时根本看不到。

以前没有这个文件，结果是每个 release 页各长一个样——手写的中文段落，或者 GitHub 自动拼的 PR 标题加一行英文 Full Changelog——而客户端更新窗口的说明栏一直是空的。

### 那一节写什么

用户能读懂的变化，不是提交信息的复制。修掉的东西说清「以前什么样、现在什么样、为什么」。

每节固定带一段「安装」：下载哪个安装包、没签名怎么过 Windows 的提示、旧版会自己增量更新。release 页是陌生人第一眼看到的地方，让他为这三行再点进 README 就是多一个流失点。

## 版本号

0.x 阶段只分两种：**用户能感觉到的行为变化 → 第二段加一**，包括要改习惯的（命令改名、界面重做）；**只是修错和内部整理 → 第三段加一**。

## 一次发版

一个提交做两件事：`mygo.json` 的 `version` 改成新版本，`CHANGELOG.md` 加 `## <版本号>` 一节。走 PR（和 `docs/conventions/delivery.md` 的一任务一分支一致），`make check` 绿了合进 main。

然后 tag 打在 main 上那个提交：

```sh
git tag v0.2.5
git push origin v0.2.5
```

tag 必须逐字等于 `v` 加 `mygo.json` 的 `version`。[.github/workflows/release.yml](.github/workflows/release.yml) 在构建前校验这一条，对不上一个字节都不建。没有这道闸时，错 tag 会把产物发到另一个版本号下面——`mygo build` 认的是配置里的版本，不是触发它的 tag。

版本号里带 `-` 的（如 `0.3.0-beta.1`）由 `mygo build` 自己按预发布发布，只有开了预发布的客户端会收到。

## 发布是人看一眼之后的动作

push tag 之后 CI 建草稿 release 并上传全部产物。等它绿了，看一眼草稿，再发布：

```sh
gh release view v0.2.5 --repo rongyuio/ALIVE
gh release edit v0.2.5 --repo rongyuio/ALIVE --draft=false
```

发布不可逆，而正文是陌生人第一眼看到的东西。看三件事：

- 正文有「安装」那一段，而且读起来像人话；
- 资产里有安装包、便携版，以及 `update-windows-amd64.json`——少了 manifest，已装的客户端就更新不到这一版；
- tag 和 `mygo.json` 的 `version` 一致。

`mygo build` 跑完自己会打出那行 `gh release edit`，不用记。

## 出处

| 规矩 | 一手出处 |
|---|---|
| 说明只有一份：`CHANGELOG.md` 里 `## <版本号>` 那一节 | `third_party/mygo/docs/updates.md:90-93「The release notes are the section of the version in CHANGELOG.md」` |
| 这一节同时进 manifest 和 release 页 | `third_party/mygo/cmd/mygo/publish.go:105「notes, _ := c.releaseNotes()」` |
| tag 必须逐字等于 `v` 加 `mygo.json` 的 `version` | `third_party/mygo/docs/github-actions.md:278-279「a wrong tag builds nothing」` |
| 发布是人看一眼之后的动作 | `third_party/mygo/docs/github-actions.md:292「Publish the draft yourself after looking at it」` |
