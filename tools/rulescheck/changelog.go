package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// checkChangelogVersion：mygo.json 的版本号必须在 CHANGELOG.md 里有一节。
//
// 判据抄的是 mygo 自己那份（third_party/mygo/internal/update/update.go 的
// ReleaseNotes）：`## <版本号>` 或 Keep a Changelog 的 `## [<版本号>]` 开头，
// 到下一个 `## ` 为止，去掉首尾空白后不能是空的。
//
// 为什么值得一条判据：这一节同时是 release 页正文和客户端更新窗口的说明。
// 缺了它 `mygo build` 会失败，但失败发生在打 tag 之后——那时 tag 已经推上去，
// 产物一个没出，而 CI 要跑几分钟才告诉你。这条判据在 PR 上就红，成本是零。
func checkChangelogVersion(root string) ([]Finding, error) {
	version, err := manifestVersion(root)
	if err != nil || version == "" {
		return nil, err // 没有 mygo.json 就没有这条判据的对象
	}
	name := "CHANGELOG.md"
	raw, rerr := os.ReadFile(filepath.Join(root, name))
	if rerr != nil {
		if os.IsNotExist(rerr) {
			return []Finding{{"changelog-version", name, 0,
				"文件不存在：发版说明只写在这一处（release 页正文和客户端更新窗口都读它）"}}, nil
		}
		return nil, rerr
	}
	if notes, line := changelogSection(string(raw), version); notes == "" {
		at := 0
		if line > 0 {
			at = line // 标题在、内容是空的
		}
		return []Finding{{"changelog-version", name, at,
			fmt.Sprintf("没有 %s 的说明：加一节 `## %s`，写清这一版用户能感觉到的变化", version, version)}}, nil
	}
	return nil, nil
}

// checkChangelogInstall：每一版的说明都要有「安装」一节，并点名这一版的安装器。
//
// 发版说明是陌生人第一眼看到的地方：装什么、怎么过 SmartScreen、旧版怎么
// 更新。文件名的形状是死的（alive-setup-<版本>-amd64.exe），能一条命令证明
// 的部分就不该靠人记得——漏了它，用户只能去翻资产列表猜哪个是安装器。
func checkChangelogInstall(root string) ([]Finding, error) {
	raw, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, s := range changelogSections(string(raw)) {
		if !strings.Contains(s.body, "### 安装") {
			out = append(out, Finding{"changelog-install", "CHANGELOG.md", s.line,
				fmt.Sprintf("%s 缺 `### 安装`：写清装哪个文件、SmartScreen 怎么过、旧版怎么更新", s.version)})
		}
		want := "alive-setup-" + strings.TrimPrefix(s.version, "v") + "-amd64.exe"
		if !strings.Contains(s.body, want) {
			out = append(out, Finding{"changelog-install", "CHANGELOG.md", s.line,
				fmt.Sprintf("%s 的安装说明没点名 `%s`", s.version, want)})
		}
	}
	return out, nil
}

type changelogEntry struct {
	version string
	line    int
	body    string
}

// changelogSections 把 CHANGELOG 按 `## ` 切成每一版，保持文件顺序。
func changelogSections(changelog string) []changelogEntry {
	var (
		entries []changelogEntry
		cur     *changelogEntry
	)
	for i, line := range strings.Split(strings.ReplaceAll(changelog, "\r\n", "\n"), "\n") {
		if rest, ok := strings.CutPrefix(line, "## "); ok {
			fields := strings.Fields(rest)
			if len(fields) == 0 {
				cur = nil
				continue
			}
			v := strings.TrimPrefix(headingVersion(fields[0]), "v")
			if v == "" || v[0] < '0' || v[0] > '9' {
				// 不是版本号标题（`## 更新说明` 这类）：不归这条判据管。
				cur = nil
				continue
			}
			entries = append(entries, changelogEntry{version: v, line: i + 1})
			cur = &entries[len(entries)-1]
			continue
		}
		if cur != nil {
			cur.body += line + "\n"
		}
	}
	return entries
}

// manifestVersion 读 mygo.json 的 version。
func manifestVersion(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "mygo.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	var c struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return "", fmt.Errorf("mygo.json: %w", err)
	}
	return strings.TrimSpace(c.Version), nil
}

// changelogSection 取出某一版的说明，和 mygo 的 update.ReleaseNotes 同一套判据：
// 标题是第一段（去掉方括号和 v 前缀）等于版本号的那个 `## ` 行，内容到下一个
// `## ` 行为止。同时返回标题所在的行号，供报错指向它。
func changelogSection(changelog, version string) (string, int) {
	version = strings.TrimPrefix(version, "v")
	var (
		notes   []string
		in      bool
		heading int
	)
	for i, line := range strings.Split(strings.ReplaceAll(changelog, "\r\n", "\n"), "\n") {
		if rest, ok := strings.CutPrefix(line, "## "); ok {
			if in {
				break
			}
			fields := strings.Fields(rest)
			in = len(fields) > 0 && strings.TrimPrefix(headingVersion(fields[0]), "v") == version
			if in {
				heading = i + 1
			}
			continue
		}
		if in {
			notes = append(notes, line)
		}
	}
	return strings.TrimSpace(strings.Join(notes, "\n")), heading
}

// headingVersion 取标题开头的版本号，从 "1.2.0"，以及 Keep a Changelog 和各类
// 发版工具写的 "[1.2.0]"、"[1.2.0](链接)" 里取。
func headingVersion(s string) string {
	if rest, ok := strings.CutPrefix(s, "["); ok {
		s, _, _ = strings.Cut(rest, "]")
	}
	return s
}
