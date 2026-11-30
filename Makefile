# ALIVE 的构建入口。所有门都在这里，`make help` 是菜单。
#
# 为什么 SHELL 是 sh：逻辑都在 tools/buildkit 的 Go 子命令里，recipe 只做一行
# 薄封装。每行 recipe 仍各自一个进程，跨行状态不存在——需要多步的事写在 Go
# 工具里。构建相关的常量（URL、哈希、lint 版本、socket 路径）仍只在本文件。
#
# 判据不在这里发明：gofmt 的检查域在 tools/gofmtcheck，AGENTS.md 的出处与
# make help 的自洽在 tools/agentscheck，lint 版本钉在下面的 LINT_VERSION。
# check 与 .github/workflows/check.yml 逐 step 对应，改一边就同步另一边。

SHELL := sh
.SHELLFLAGS := -c
.DEFAULT_GOAL := help

# libmpv：地址与两道哈希。改任一个都要同时改 third_party/mpv/README.md。
MPV_DLL      := third_party/mpv/bin/libmpv-2.dll
MPV_CACHE    := third_party/mpv/.cache
MPV_URL      ?= https://github.com/shinchiro/mpv-winbuild-cmake/releases/download/20261111/mpv-dev-x86_64-20261111-git-bcde6b93cc.7z
MPV_7Z_SHA   ?= 273c079b11ea5575822f972756f4c9a71149a5c10130353abeb8586738938452
MPV_SHA      ?= 88504ee5560942a955405e99dfb5971368e4cf851321f36565bf2a667271db1b

# 与 .github/workflows/check.yml 的 `version:` 是同一个值。
LINT_VERSION ?= v2.15.0

E2E_SOCKET := .tmp/e2e/alive.sock

# recipe 的输出由 Go 工具写 UTF-8；中文说明留在注释与 HELP_TEXT 里。
# HELP_TEXT 由 make 自己用 $(info) 写，不经过 shell。

# INTERNAL: （暂无：本文件的每个目标都进了 help）

define HELP_TEXT
用法：make <target>

开发
dev                 go run .：落 %APPDATA%\ALIVE Dev，不碰正式版的数据
                   引擎自己找仓库里的 libmpv；DLL 不在就先自动取
mock                ALIVE_MOCK=danmu：在播、有弹幕、画面停在封面
mock-offline        ALIVE_MOCK=offline：未开播的空态
mock-blocked        ALIVE_MOCK=blocked：取流/弹幕返 ErrBlocked
mock-timeout        ALIVE_MOCK=timeout：取流/弹幕返 DeadlineExceeded
e2e                 带 automation 插件的真窗口，socket 在 .tmp/e2e/alive.sock
                   没有构建产物：跑的是 go run，截图证据写进 .tmp/e2e/

构建
deps                取 libmpv 的 7z、验两道 sha256、只抽出 libmpv-2.dll
                   dev / e2e / build 缺 DLL 时会自己跑它，不用先记一条命令
build               go tool mygo build -platform windows/amd64，出到 build/
clean               删 build/（字面量，没有变量可拼错）

检查：与 .github/workflows/check.yml 逐 step 对应
check               全部：fmt-check vet lint agents-check rules-check test race
fmt-check           只查不改
fmt                 gofmt -w，判据与 fmt-check 同一份
vet                 三个构建面（无 tag / mock / e2e）+ go tool mygo vet
lint                golangci-lint，版本必须与 CI 钉的一致
test                go test -tags mock ./... -count=1
race                go test -tags mock -race（要 gcc：-race 要 cgo）
agents-check        规矩文档集合的路径与出处，以及 make help 与目标集
rules-check         可机械化的规矩：反向依赖、平台分支、落盘、密钥
hooks               把 core.hooksPath 指到 .githooks

工具
doctor              go tool mygo doctor：这台机器缺什么
i18n-check          go tool mygo i18n check：目录里的 zh-Hans.json
install-skills      更新 .agents/skills/，跟着 CLI 版本走
migrate-ui          旧元素 API 迁移预览，不改文件
endef

.PHONY: help dev mock mock-offline mock-blocked mock-timeout e2e \
        deps build clean \
        check fmt-check fmt vet lint test race agents-check rules-check hooks \
        doctor i18n-check install-skills migrate-ui

# 用 $(info) 而不是 echo：define 里的多行文本当 shell 参数会被拆开、
# 引号被吃掉（实测：换行变成两条语句）。$(info) 由 make 自己写 stdout，不经过 shell。
# 第二行只为让目标有东西可执行——全是空行的目标会让 make 打一句 Nothing to be done。
# 注意：Go 工具参数里的 $ 要写 $$——单个 $ 会被 make 当成自己的变量吃掉。
help:
	@$(info $(HELP_TEXT))
	@true
# ---------------------------------------------------------------- 开发

# 用 go run 而不是带图标/清单的开发构建：这一层跑的是仓库里的 main.go，不建
# .mygo 下的开发包，也不重启进程。带图标/清单的那种是 `go tool mygo dev`，
# 那是另一件事，不进这个 Makefile（写进 recipe 会被 agents-check 拦下）。
#
# 这里不设 ALIVE_MPV_LIB，也不需要设：go run 的 exe 在 Go 的构建目录里，引擎
# 找不到 exe 旁边的 DLL 之后会自己往上找仓库里的 third_party/mpv/bin
# （internal/playback/engine.go 的 libraryPath，第三条搜索路径）。环境变量留给排障。
#
# 前置是**文件**规则（见下面的 $(MPV_DLL)），不是一条要人记住的命令：DLL 不在
# 就先自动取，取完再起。引擎那边照样会报 ErrBackend，两条路说的是同一件事。
dev: $(MPV_DLL)
	@go run .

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

# 跨行状态全在 Go 工具里：make 的每行是独立进程，「在就别下、不在就下、验包、
# 抽单文件、验 DLL」这条链没法拆成行。哈希留在本文件，工具只收参数。
deps:
	@go run ./tools/buildkit fetch-mpv -url '$(MPV_URL)' -archive-sha '$(MPV_7Z_SHA)' -dll-sha '$(MPV_SHA)' -dll '$(MPV_DLL)' -cache '$(MPV_CACHE)'

# dev / e2e / build 的共同前置：文件不在才取。写成文件规则而不是"记得先跑
# deps"——裸克隆下来第一条 make dev 就该把 mpv 一起准备好。
$(MPV_DLL):
	@$(MAKE) --no-print-directory deps

# 只发 Windows：界面是 D3D11，播放走 libmpv 的 DLL，别的平台没有意义。
# mygo.json 的 resources 里有 libmpv-2.dll，缺了它打包会报缺哪个资源。
build: $(MPV_DLL)
	@go tool mygo build -platform windows/amd64

# 删的是字面量，没有变量可拼错、可覆盖；两次跑一样的退出码。
clean:
	@go run ./tools/buildkit clean

# ---------------------------------------------------------------- 检查

check: fmt-check vet lint agents-check rules-check test race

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

agents-check:
	@go run ./tools/agentscheck -prose '$(AGENTS_PROSE)'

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

# 只预览。加 -write 才改文件，那是另一次决定。
migrate-ui:
	@go tool mygo migrate-ui .