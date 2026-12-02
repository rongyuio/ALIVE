# ALIVE 的构建入口。所有门都在这里，`make help` 是菜单。
#
# 为什么 SHELL 是 sh：逻辑都在 tools/buildkit 的 Go 子命令里，recipe 只做一行
# 薄封装。每行 recipe 仍各自一个进程，跨行状态不存在——需要多步的事写在 Go
# 工具里。构建相关的常量（URL、哈希、lint 版本、socket 路径）各自只有一份：
# lint 与 socket 在本文件，libmpv 的地址与两道 sha256 在 tools/buildkit 的
# fetch_mpv.go（CI 没有 make，两边要调同一条命令）。
#
# libmpv 从上游取，不从我们自己发的任何东西取：mpv 官方不发 Windows 二进制，
# 第三方构建（shinchiro）只发整个 .7z，所以取包、验包、抽单文件这三步在我们
# 这边。产物落 resources/libmpv-2.dll（不入库），之后它就是一个普通资源——
# 打包时拷到 exe 旁边，`mygo dev` 拷进开发包，`go run` 下 PathResources 就是
# 仓库的 resources/。运行时只听 PathResources 一个地方。
#
# 判据不在这里发明：gofmt 的检查域在 tools/gofmtcheck，AGENTS.md 的出处与
# make help 的自洽在 tools/agentscheck，技能与 CLI 版本的一致在 tools/skillscheck，
# lint 版本钉在下面的 LINT_VERSION。
# check 与 .github/workflows/check.yml 逐 step 对应，改一边就同步另一边。

SHELL := sh
.SHELLFLAGS := -c
.DEFAULT_GOAL := help

# libmpv 是构建输入，不是源码。两个目标都只调同一行命令。
MPV_DLL := resources/libmpv-2.dll

# 与 .github/workflows/check.yml 的 `version:` 是同一个值。
LINT_VERSION ?= v2.15.0

E2E_SOCKET := .tmp/e2e/alive.sock

# recipe 的输出由 Go 工具写 UTF-8；中文说明留在注释与 HELP_TEXT 里。
# HELP_TEXT 由 make 自己用 $(info) 写，不经过 shell。

# INTERNAL: （暂无：本文件的每个目标都进了 help）

define HELP_TEXT
用法：make <target>

开发
dev                 go tool mygo dev：开发包落 .mygo/dev，名字是 ALIVE Dev
                   改 Go 代码/配置/图标/资源/语言目录会重编重启
mock                ALIVE_MOCK=danmu：在播、有弹幕、画面停在封面
mock-offline        ALIVE_MOCK=offline：未开播的空态
mock-blocked        ALIVE_MOCK=blocked：取流/弹幕返 ErrBlocked
mock-timeout        ALIVE_MOCK=timeout：取流/弹幕返 DeadlineExceeded
e2e                 带 automation 插件的真窗口，socket 在 .tmp/e2e/alive.sock
                   没有构建产物：跑的是 go run，截图证据写进 .tmp/e2e/

构建
deps                从上游的 7z 取 libmpv-2.dll 到 resources/，验包与 DLL 两道 sha256
                   dev / e2e / build 缺库时会自己跑它，不用先记一条命令
build               go tool mygo build -platform windows/amd64，出到 build/
                   同时也是打包门的判据：check 的最后一步就是它
clean               删 build/（字面量，没有变量可拼错）

检查：与 .github/workflows/check.yml 逐 step 对应
check               全部：fmt-check vet lint agents-check skills-check rules-check test race build
fmt-check           只查不改
fmt                 gofmt -w，判据与 fmt-check 同一份
vet                 三个构建面（无 tag / mock / e2e）+ go tool mygo vet
lint                golangci-lint，版本必须与 CI 钉的一致
test                go test -tags mock ./... -count=1
race                go test -tags mock -race（要 gcc：-race 要 cgo）
agents-check        规矩文档集合的路径与出处，以及 make help 与目标集
skills-check        技能与 CLI 一致，.claude 指针与 .agents 生成结果一致
rules-check         可机械化的规矩：反向依赖、平台分支、落盘、密钥
hooks               把 core.hooksPath 指到 .githooks

工具
doctor              go tool mygo doctor：这台机器缺什么
i18n-check          go tool mygo i18n check：目录里的 zh-Hans.json
install-skills      更新 .agents/skills/，并按它生成 .claude/skills/ 副本
migrate-ui          旧元素 API 迁移预览，不改文件
endef

.PHONY: help dev mock mock-offline mock-blocked mock-timeout e2e \
        deps build clean \
        check fmt-check fmt vet lint test race agents-check skills-check rules-check hooks \
        doctor i18n-check install-skills migrate-ui

# 用 $(info) 而不是 echo：define 里的多行文本当 shell 参数会被拆开、
# 引号被吃掉（实测：换行变成两条语句）。$(info) 由 make 自己写 stdout，不经过 shell。
# 第二行只为让目标有东西可执行——全是空行的目标会让 make 打一句 Nothing to be done。
# 注意：Go 工具参数里的 $ 要写 $$——单个 $ 会被 make 当成自己的变量吃掉。
help:
	@$(info $(HELP_TEXT))
	@true
# ---------------------------------------------------------------- 开发

# 开发走 `go tool mygo dev`：开发包落 .mygo/dev/<os>-<arch>，名字是 "ALIVE Dev"，
# identifier 是 <identifier>.dev，资源、图标、清单、native 库都由 CLI 装好，改
# Go 代码/配置/图标/资源/语言目录自己重编重启（cli.md:90 起）。
#
# 以前这里是 `go run .`，然后是三个补偿：main 里 SetName、engine 里往上找仓库
# 中的 DLL、appdir 里自己拼目录。那些补偿现在都不需要了。
#
# libmpv 不用先记一条命令：它是 `$(MPV_DLL)` 这个文件规则的前置，缺了先自动取。
dev: $(MPV_DLL)
	@go tool mygo dev .

# mock 是一个构建标签（internal/live/mock.go 只在 -tags mock 下存在），
# 场景由 ALIVE_MOCK 选。不给标签就没有这条链路，给了标签不设变量就是 danmu。
mock:
	@go run ./tools/buildkit run -env ALIVE_MOCK=danmu -- run -tags mock .

mock-offline:
	@go run ./tools/buildkit run -env ALIVE_MOCK=offline -- run -tags mock .

mock-blocked:
	@go run ./tools/buildkit run -env ALIVE_MOCK=blocked -- run -tags mock .

mock-timeout:
	@go run ./tools/buildkit run -env ALIVE_MOCK=timeout -- run -tags mock .

# automation 插件只在 e2e 标签下 import（automation_e2e.go）。它只认准
# MYGO_AUTOMATION 这个变量，socket 的父目录得先存在。
#
# 上一次中断留下的 socket 不用清：插件自己会接管（listen.go:13「A socket left
# there by an app that ended without closing it is removed」）。实测：杀掉进程后
# 留下 0 字节的 alive.sock，下一次起进程直接接管，mtime 跟着新进程走。
e2e: $(MPV_DLL)
	@go run ./tools/buildkit run -socket-dir $(patsubst %/,%,$(dir $(E2E_SOCKET))) -env MYGO_AUTOMATION=$(E2E_SOCKET) -- run -tags e2e .

# ---------------------------------------------------------------- 构建

# libmpv 从上游取，不从我们自己发的任何东西取：地址与两道 sha256 钉在
# tools/buildkit 的 fetch_mpv.go 里（CI 没有 make，也要能调同一条命令）。
# 它抽出来的就是 `$(MPV_DLL)`：一个普通的应用资源。
#
# 写成文件规则而不是「记得先跑 deps」：裸克隆下来第一条 make dev 就该把库
# 一起准备好。工具自己对已就位且哈希相符的 DLL 短路，所以 `make deps` 也
# 可以随手跑——它是「验一遍」，不是「再下一次」。
deps:
	@go run ./tools/buildkit fetch-mpv

$(MPV_DLL):
	@$(MAKE) --no-print-directory deps

# 只发 Windows：界面是 D3D11，播放走 libmpv 的 DLL，别的平台没有意义。
#
# 这一步同时是打包门：check 的最后一项。它能过，就说明应用能成包、资源齐全、
# 安装器能做得出来——否则要等打 tag 才发现。
build: $(MPV_DLL)
	@go tool mygo build -platform windows/amd64

# 删的是字面量，没有变量可拼错、可覆盖；两次跑一样的退出码。
clean:
	@go run ./tools/buildkit clean

# ---------------------------------------------------------------- 检查

check: fmt-check vet lint agents-check skills-check rules-check test race build

fmt-check:
	@go run ./tools/gofmtcheck

# 写模式和检查模式是同一个程序的两种模式：排除规则只有一份，分叉的表现是
# 「make fmt 跑过了，make fmt-check 还是红」。
fmt:
	@go run ./tools/gofmtcheck -w

# 三个构建面：不带 tag 是全量代码，mock 面只有假数据层，e2e 面只有 automation
# 的 import。少一个面，那个文件就是零静态检查的。
vet:
	@go build ./...
	@go vet ./...
	@go vet -tags mock ./...
	@go build -tags e2e ./...
	@go vet -tags e2e ./...
	@go tool mygo vet .

# 版本不符就不往下跑：不同版本给不同结论，比「红了」更误导。
lint:
	@go run ./tools/buildkit preflight -tool golangci-lint -want $(LINT_VERSION)
	@golangci-lint run --build-tags mock ./...

test:
	@go test -tags mock ./... -count=1

# -race 要 cgo，cgo 要 C 编译器。缺了就说缺什么，不让人对着
# `exec: gcc: not found` 猜。
race:
	@go run ./tools/buildkit preflight -tool gcc
	@go test -tags mock ./... -race -count=1

# 出处表跟着规则走：AGENTS.md 与每份规则文档各带自己那张，判据认一个集合。
# 这份清单就是「规矩住在哪」，加一份文档就加一项。
AGENTS_PROSE = docs/conventions/ui.md,docs/conventions/testing.md,docs/conventions/artifacts.md,docs/conventions/boundaries.md,docs/conventions/delivery.md,docs/conventions/release.md,CODING_STANDARDS.md

# 组件 README 也要有人管路径。以前只验 doc/reference，于是 `doc/reference/measurements.md`
# 被删掉后，`third_party/mpv/README.md` 里那句指向它的话一直活着——直到把这份
# README 重写时才看见。现在它们的反引号路径也进判据。
AGENTS_DOCS = doc/reference/mygo.md,doc/reference/onevra.md,internal/playback/README.md,third_party/mpv/README.md

agents-check:
	@go run ./tools/agentscheck -prose '$(AGENTS_PROSE)' -docs '$(AGENTS_DOCS)'

# 技能是跟着 CLI 版本走的文件：升级 MyGo 时上游会顺手改技能正文（v0.11.1 就把
# mygo-native-modules 里「native.View 只有 Swift」改成「Swift 或 Kotlin」），
# 而漏装没有症状——构建不红、测试不响，只是 agent 从此读到一份过期的规矩。
# 判据在 tools/skillscheck：让 CLI 自己在临时目录写一份，再逐字节比；.claude/skills
# 的副本也按 .agents/skills 重新生成再逐字节比。
skills-check:
	@go run ./tools/skillscheck

# 能被一条命令证伪的规矩都进这里：反向依赖、平台分支、落盘路径、密钥形态。
# 判据只写在 tools/rulescheck，CI 调的是同一个程序。
rules-check:
	@go run ./tools/rulescheck

# 钩子进仓库，判据进 tools/gofmtcheck；钩子自己写一份排除列表就会和 CI 分叉。
hooks:
	@git config core.hooksPath .githooks
	@echo 'hooks: core.hooksPath -> .githooks'

# ---------------------------------------------------------------- 工具

doctor:
	@go tool mygo doctor

i18n-check:
	@go tool mygo i18n check .

install-skills:
	@go tool mygo install-skills .
	@go run ./tools/skillscheck -write

# 只预览。加 -write 才改文件，那是另一次决定。
migrate-ui:
	@go tool mygo migrate-ui .