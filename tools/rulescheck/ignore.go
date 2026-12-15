package main

import (
	"os"
	"path/filepath"
	"strings"
)

// ignoreMust 是必须真的被挡在库外的生成物与构建输入。
//
// 每一行都对应 `doc/conventions/artifacts.md` 的一个「唯一位置」。少了其中
// 一条，`git add -A` 就会一声不响地吃进可再生成的产物——`.mygo/` 里是整份
// 开发包（含 121MB 的 libmpv 副本），`build/` 里是打包产物，`resources/`
// 里的 DLL 是构建输入，`.tmp/` 里是 socket 与截图，`*.syso` 是构建中断的
// 残留，`mygo-update.key` 是更新签名私钥。
var ignoreMust = []string{
	"/build/",
	"/resources/libmpv-2.dll",
	"/.mygo/",
	"/.tmp/",
	"*.syso",
	"mygo-update.key",
}

// checkIgnoredBuildDirs：构建目录必须在 .gitignore 里，而且是指名道姓的那一条。
//
// 判据落在整行相等：`/.mygo` 少一个斜杠会连 `internal/.../mygo` 一起挡，
// 而 `**/.mygo` 这种通配会让「东西放错地方」变成「被藏起来」——AGENTS 里那条
// 「每一条 ignore 都必须能指出一个唯一位置」就是这个意思。
func checkIgnoredBuildDirs(root string) ([]Finding, error) {
	const name = ".gitignore"
	raw, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		return []Finding{{"build-dir-ignored", name, 0, "读不到：" + err.Error()}}, nil
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		have[strings.TrimSpace(line)] = true
	}
	var out []Finding
	for _, want := range ignoreMust {
		if !have[want] {
			out = append(out, Finding{"build-dir-ignored", name, 0,
				"缺 `" + want + "`：工具的工作目录会进库（可再生成的构建产物，含 116MB 的 native 库副本）"})
		}
	}
	return out, nil
}
