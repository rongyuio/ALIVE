# 发版与发布

打 tag、写更新说明、发布 release 之前读这份。

## 说明只有一份：`CHANGELOG.md` 里 `## <版本号>` 那一节

这一节同时进 manifest 和 release 页：客户端的「检查更新」窗口显示的说明、GitHub release 页的正文，都是它。

`mygo build` 读 `CHANGELOG.md`（`updates.changelog` 的默认值），把这一节写进 `update-windows-amd64.json`。文件在、这一节不在，构建直接失败。

所以别在 release 页上手改正文。改了这一版，下一版又回到自动生成的 PR 标题列表；而且客户端更新窗口读的是 manifest，不是 release 页，手改的东西用户在更新时根本看不到。

以前没有这个文件，结果是每个 release 页各长一个样——手写的中文段落，或者 GitHub 自动拼的 PR 标题加一行英文 Full Changelog——而客户端更新窗口的说明栏一直是空的。

### 那一节写什么

用户能读懂的变化，不是提交信息的复制。修掉的东西说清「以前什么样、现在什么样、为什么」。

每节固定带一段「安装」，写三件事：装什么（`alive-setup-<版本>-amd64.exe`，可带 `install.ps1` 那一行）、安装器没签名怎么过 Windows 的提示、旧版会自己增量更新。release 页是陌生人第一眼看到的地方，让他为这几行再点进 README 就是多一个流失点。

**Windows 只发安装器。** 文档的平台表里 Windows 那一行是「exe + 应用自己的文件 + 安装器，有 updates 才有 `install.ps1`」，没有压缩包；`.tar.gz` 只在 Linux 那一行，那是给 `install.sh` 用的。`-upload` 确实也会传 `alive-<版本>-windows-amd64.tar.gz`、`update-windows-amd64.json` 和增量包，但它们是给已装客户端自更新用的 payload，**不是下载项**，不要写进安装段。原文：`third_party/mygo/docs/updates.md:76「the app as installed」`。

真要只发「应用自己的文件」，文档给的办法是 `mygo build -skip-installer`——「the build has the app's files to ship as you choose」，压成什么由分发者自己定，MyGo 不产。所以本项目不提供便携包；也别把更新包改个叫法顶上。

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

## 安装器签名

现在没有代码签名证书，所以安装器未签名，用户首次运行要过 SmartScreen（说明里的那一行就是为此）。更新包是签了名的（Ed25519，`MYGO_UPDATER_PRIVATE_KEY`），两件事别混。

证书到手后：安装器签名走 `windows.certificate`（`.pfx` 路径，密码进仓库 secret `MYGO_WINDOWS_CERTIFICATE_PASSWORD`，`release.yml` 的 build 步骤把它传给构建）。证书在硬件令牌或云签名服务（如 Azure Trusted Signing）里的话，改走 `windows.signCommand`，不要自己另写一个 signtool 步骤。

## 发布是人看一眼之后的动作

push tag 之后 CI 建草稿 release 并上传全部产物。等它绿了，看一眼草稿，再发布：

```sh
gh release view v0.2.5 --repo rongyuio/ALIVE
gh release edit v0.2.5 --repo rongyuio/ALIVE --draft=false
```

发布不可逆，而正文是陌生人第一眼看到的东西。看三件事：

- 正文有「安装」那一段，而且读起来像人话；
- 资产里有安装器、`install.ps1`、`SHA256SUMS`（这三样是给人下载的），以及 `alive-<版本>-windows-amd64.tar.gz`、`update-windows-amd64.json`、增量包（这三样是给已装客户端自更新用的）——少了 manifest，已装的客户端就更新不到这一版；
- tag 和 `mygo.json` 的 `version` 一致。

`mygo build` 跑完自己会打出那行 `gh release edit`，不用记。

## 出处

| 规矩 | 一手出处 |
|---|---|
| 说明只有一份：`CHANGELOG.md` 里 `## <版本号>` 那一节 | `third_party/mygo/docs/updates.md:90-93「The release notes are the section of the version in CHANGELOG.md」` |
| 这一节同时进 manifest 和 release 页 | `third_party/mygo/cmd/mygo/publish.go:105「notes, _ := c.releaseNotes()」` |
| Windows 只发安装器 | `third_party/mygo/docs/distribution.md:49「My App.exe, the files of the app, and the installer」` |
| tag 必须逐字等于 `v` 加 `mygo.json` 的 `version` | `third_party/mygo/docs/github-actions.md:278-279「a wrong tag builds nothing」` |
| 安装器签名走 `windows.certificate` | `third_party/mygo/docs/distribution.md:685「Unsigned apps make SmartScreen warn users」` |
| 发布是人看一眼之后的动作 | `third_party/mygo/docs/github-actions.md:292「Publish the draft yourself after looking at it」` |
