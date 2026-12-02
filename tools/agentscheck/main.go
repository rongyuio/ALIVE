// Command agentscheck 校验 AGENTS.md 里能被机器证明的那部分：
//
//  1. 正文里出现的每个 `make <target>` 都真的在 Makefile 里有；
//  2. 每个反引号里的路径都存在，每个 `ui.X`/`mygo.X` 之类都是钉住版本里真实的导出名；
//  3. §出处 那几张表：右栏 file:line「原话」必须真的落在那几行，左栏那句话必须仍然
//     出现在集合里某份文件的正文中——表和正文不可能走散。表可以分散在多份文件里
//     （AGENTS.md 与每份规则文档各带自己那张），判据认一个集合；
//  4. make help 与 Makefile 的目标集双向一致：help 里列的必须真存在，真存在的必须
//     在 help 里（或写进 `# INTERNAL:` 那行白名单）。help 是自述，不验就会骗人。
//
// doc/reference/ 下的文档只验路径与行号（文档会随代码漂，行号越界就报）。
//
// 用法（仓库根）：go run ./tools/agentscheck
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

var (
	// defaultProse 是带出处表的规则文档：每份各带自己那张表。
	defaultProse = []string{
		"docs/conventions/ui.md",
		"docs/conventions/testing.md",
		"docs/conventions/artifacts.md",
		"docs/conventions/boundaries.md",
		"docs/conventions/delivery.md",
		"docs/conventions/release.md",
		"CODING_STANDARDS.md",
	}
	// defaultDocs 是组件 README：只验反引号里的路径与行号。
	defaultDocs = []string{
		"doc/reference/mygo.md",
		"doc/reference/onevra.md",
		"internal/playback/README.md",
		"third_party/mpv/README.md",
	}
)

func main() {
	agents := flag.String("agents", "AGENTS.md", "主工程契约（必须含 ## 出处）")
	// 这两份清单是「规矩住在哪」的唯一出处：Makefile 与 CI 都只是跑这一条命令，
	// 不再各抄一份。加一份规则文档只改这里。
	prose := flag.String("prose", strings.Join(defaultProse, ","), "一起校验的规则文档，逗号分隔；含 ## 出处 的连它那张表一起验")
	docs := flag.String("docs", strings.Join(defaultDocs, ","), "跟着一起验的文档")
	root := flag.String("root", ".", "仓库根")
	mygo := flag.String("mygo", "third_party/mygo", "钉住的 MyGo 源码（相对 root）")
	flag.Parse()

	c := &checker{root: *root, mygo: filepath.Join(*root, *mygo)}
	var problems []string

	var set []doc
	for _, name := range append([]string{*agents}, splitList(*prose)...) {
		if name == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(*root, name))
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		set = append(set, doc{name: name, text: string(raw)})
	}

	// 判据对集合里每一份文件都成立：反引号里的路径要存在，说的 make 目标要真实。
	seen := map[string]bool{}
	for _, d := range set {
		problems = append(problems, c.checkCommands(d.text, seen)...)
		problems = append(problems, c.checkPathsAndSymbols(d.text)...)
	}
	problems = append(problems, c.checkMakeTargets()...)
	problems = append(problems, c.checkAppendixSet(set)...)
	problems = append(problems, c.checkNoRedirect()...)

	for _, d := range strings.Split(*docs, ",") {
		if d = strings.TrimSpace(d); d == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(*root, d))
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		problems = append(problems, c.checkPathsAndSymbols(string(raw))...)
	}

	if len(problems) > 0 {
		fmt.Printf("%d 处不通过：\n", len(problems))
		for _, p := range problems {
			fmt.Println("  -", p)
		}
		os.Exit(1)
	}
	fmt.Printf("agents-check ok：%d 条规矩有出处、%d 个引用立得住、%d 个路径/符号存在、"+
		"%d 个 make 目标真实、%d 个目标与 help 对得上、%d 行没有重定向系统路径\n",
		c.rules, c.cites, c.paths, c.makes, c.targets, c.clean)
}

type checker struct {
	root string
	mygo string

	rules   int
	cites   int
	paths   int
	makes   int
	targets int
	clean   int                        // Makefile 里过了重定向检查的行数
	syms    map[string]map[string]bool // 包名 → 导出的名字
}

var (
	// 出处列：`path:12-13「原话」`（缩写或完整路径都行）
	citeRe  = regexp.MustCompile(`([A-Za-z0-9_./\-]+\.(?:md|go)|Makefile|\.gitignore):(\d+)(?:-(\d+))?「([^」]*)」`)
	aliasRe = regexp.MustCompile("^\\|\\s*`([^`]+)`\\s*\\|\\s*`([^`]+)`\\s*\\|\\s*$")
	tickRe  = regexp.MustCompile("`([^`]+)`")
	symRe   = regexp.MustCompile(`^([a-z][a-z0-9]*)\.([A-Z][A-Za-z0-9_]*)$`)
	lineRe  = regexp.MustCompile(`:(\d+)(?:[,-](\d+))?$`)
	makeRe  = regexp.MustCompile(`\bmake ([a-z][a-z0-9-]*)`)

	// Makefile 的目标行、HELP_TEXT 块、内部目标白名单。
	targetLineRe = regexp.MustCompile(`(?m)^([a-z][a-z0-9-]*):`)
	helpBlockRe  = regexp.MustCompile(`(?s)define HELP_TEXT\n(.*?)\nendef`)
	helpEntryRe  = regexp.MustCompile(`^([a-z][a-z0-9-]+)\s`)
	internalRe   = regexp.MustCompile(`(?m)^#\s*INTERNAL:\s*(.+)$`)
)

// 本机跑起来/构建过才有、不入库的路径：存在才查，不存在不算错。
//
// `resources/libmpv-2.dll` 是构建输入（`make deps` 从上游取出，gitignore），
// 裸克隆上就不存在——但它确实是应用资源里的一个真实位置，文档就得能指名它。
var runtimeDirs = []string{".tmp/", ".mygo/", "build/", "resources/libmpv-2.dll"}

// checkCommands：正文提到的 make 目标都得在 Makefile 里。
//
// 判据是 Makefile 的**目标行**，不是全文出现过的词。上一版用 `\b<name>\b`
// 全文匹配，结果 Makefile 注释里那句 "mygo dev" 让 AGENTS.md 的 `make dev`
// 蒙混过关——目标早就删了，检查还是绿的。机器检查自己漏了，比没有更糟。
func (c *checker) checkCommands(text string, seen map[string]bool) []string {
	raw, err := os.ReadFile(filepath.Join(c.root, "Makefile"))
	if err != nil {
		return []string{"读不到 Makefile：" + err.Error()}
	}
	mk := string(raw)
	targets := map[string]bool{}
	for _, m := range targetLineRe.FindAllStringSubmatch(mk, -1) {
		targets[m[1]] = true
	}
	var problems []string
	for _, m := range makeRe.FindAllStringSubmatch(text, -1) {
		t := m[1]
		if seen[t] {
			continue
		}
		seen[t] = true
		c.makes++
		if !targets[t] {
			problems = append(problems, "make 目标不存在："+t)
		}
	}
	return problems
}

// noRedirect 是 recipe 和变量定义里不许出现的东西。每一条都对应一次真实事故。
var noRedirect = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile(`\$env:(?:APPDATA|LOCALAPPDATA|USERPROFILE|HOME)\s*=`),
		"重定向了系统默认路径；把它留在默认位置"},
	{regexp.MustCompile(`\$HOME\b|\$\{HOME\}|\$\(\s*HOME\s*\)`),
		"引用了 HOME——$HOME / ${HOME} / $(HOME) 三种写法都指向 %USERPROFILE%，手误一次就是静默的"},
	{regexp.MustCompile(`\b[A-Z][A-Z0-9]*_HOME\s*[:?]?=`),
		"变量名带 _HOME；拼错成 $(HOME) 就是 %USERPROFILE%，而且静默"},
}

// checkNoRedirect：Makefile 里不许再出现"把系统路径挪进项目"这件事。
//
// 两次删用户目录的事故都是这么来的：为了让开发和测试不写真实 %APPDATA%，
// 每条 recipe 前面拼 `$env:APPDATA='$(DEV_HOME)/Roaming'`；为了让这句成立，
// 又发明 DEV_HOME/TEST_HOME 变量和 dev-home/test-home 目录。而 pwsh 里
// $home 和 $HOME 是同一个**只读**变量——赋值抛的是非终止 WriteError，
// 脚本继续、退出码 0，下一句 Remove-Item 就打在真主目录上。
//
// 判据只落在代码行上（recipe 行和变量定义行），注释行跳过：
// 注释里写"为什么删掉"是有价值的教材，不算违规。
//
// 曾经还有一条 `mygo dev` 的禁令，理由是它会在仓库里建 .mygo/dev。那个顾虑现在
// 由两条更好的东西接住：/.mygo/ 进了 .gitignore（tools/rulescheck 的
// build-dir-ignored 守着），而开发入口本来就该是 `mygo dev`——它自己命名开发版、
// 装资源、装 native 库、改文件就重编重启（third_party/mygo/docs/cli.md:90 起）。
// 用 go run 代替它，是拿三个手写补偿去换一条禁令。
func (c *checker) checkNoRedirect() []string {
	raw, err := os.ReadFile(filepath.Join(c.root, "Makefile"))
	if err != nil {
		return []string{"读不到 Makefile：" + err.Error()}
	}
	var problems []string
	for i, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		c.clean++
		for _, r := range noRedirect {
			if r.re.MatchString(line) {
				problems = append(problems, fmt.Sprintf("Makefile:%d %s（这一行：%s）", i+1, r.why, trimmed))
			}
		}
	}
	return problems
}

// checkPathsAndSymbols：反引号里的项目路径要存在（顺带查 `path:NN` 的行号没越界），
// `pkg.Exported` 要是真导出名。代码块里的不算——那里是示例。
func (c *checker) checkPathsAndSymbols(text string) []string {
	var problems []string
	aliases := parseAliases(strings.Split(text, "\n"))
	for _, m := range tickRe.FindAllStringSubmatch(stripFences(text), -1) {
		tok := strings.TrimSpace(m[1])
		if tok == "" || strings.ContainsAny(tok, " =<>…%\"'「」") || strings.HasPrefix(tok, "http") {
			continue
		}
		if p := tok; strings.Contains(p, "/") && !strings.ContainsAny(p, "*\\") {
			ref, line := p, 0
			if loc := lineRe.FindStringSubmatch(p); loc != nil {
				ref = lineRe.ReplaceAllString(p, "")
				line, _ = strconv.Atoi(loc[1])
			}
			if !projectPath(ref) {
				continue // Go import 路径、别的仓库路径，不归这里管
			}
			if isRuntime(ref) && !exists(filepath.Join(c.root, filepath.FromSlash(ref))) {
				continue
			}
			c.paths++
			target, ok := c.resolvePath(ref, aliases)
			if !ok {
				problems = append(problems, "路径不存在："+ref)
				continue
			}
			if line > 0 {
				if src, err := os.ReadFile(target); err == nil {
					if n := strings.Count(string(src), "\n") + 1; line > n {
						problems = append(problems, fmt.Sprintf("行号越界：%s 只有 %d 行", ref, n))
					}
				}
			}
			continue
		}
		sym := strings.TrimLeft(tok, "*")
		sm := symRe.FindStringSubmatch(sym)
		if sm == nil {
			continue
		}
		c.paths++
		ok, err := c.hasSymbol(sm[1], sm[2])
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		if !ok {
			problems = append(problems, fmt.Sprintf("符号不存在：%s（包 %s 里没有导出 %s）", tok, sm[1], sm[2]))
		}
	}
	return problems
}

// doc 是判据作用的一份文本：AGENTS.md 或某份规则文档。
type doc struct {
	name string
	text string
}

// bodyOf 去掉 `## 出处` 之后的部分——表里的引用不是「正文」。
func bodyOf(text string) string {
	if i := strings.Index(text, "\n## 出处"); i >= 0 {
		return text[:i]
	}
	return text
}

// appendixOf 取出 `## 出处` 那一节；没有这一节就返回 false（规则文档可以
// 没有表，AGENTS.md 必须有一份——那份由集合里至少一份带表来保证）。
func appendixOf(text string) ([]string, bool) {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "## 出处" {
			return lines[i:], true
		}
	}
	return nil, false
}

// checkAppendixSet：§出处 那张表可能分散在多个文件里——AGENTS.md 与每份规则
// 文档各带自己那张。判据不变：左栏那句话必须还出现在集合里某份文件的正文中，
// 右栏的 file:line「原话」必须在那里立得住。表和正文走散，就跑红。
func (c *checker) checkAppendixSet(set []doc) []string {
	bodies := make([]string, 0, len(set))
	hasAppendix := false
	for _, d := range set {
		bodies = append(bodies, bodyOf(d.text))
		if _, ok := appendixOf(d.text); ok {
			hasAppendix = true
		}
	}
	if !hasAppendix {
		return []string{"集合里找不到 `## 出处` 那一节"}
	}
	body := norm(strings.Join(bodies, " "))

	var problems []string
	for _, d := range set {
		lines, ok := appendixOf(d.text)
		if !ok {
			continue
		}
		aliases := parseAliases(strings.Split(d.text, "\n"))
		for _, l := range lines {
			t := strings.TrimSpace(l)
			if !strings.HasPrefix(t, "|") || strings.HasPrefix(t, "|---") {
				continue
			}
			cells := strings.Split(t, "|")
			if len(cells) < 3 {
				continue
			}
			left, right := cells[1], cells[2]
			if lt := strings.TrimSpace(left); lt == "正文里的规矩" || lt == "规矩" {
				continue // 表头
			}
			if !strings.Contains(body, norm(left)) {
				problems = append(problems, fmt.Sprintf("%s：出处表的左栏在正文里找不到：%q（表和正文走散了）", d.name, strings.TrimSpace(left)))
				continue
			}
			c.rules++
			found := false
			for _, m := range citeRe.FindAllStringSubmatch(right, -1) {
				ref, from, to, quote := m[1], m[2], m[3], m[4]
				// 这一行确实带了 `file:line「原话」`，后面的失败各自单独报，
				// 不再补一句「没有可验的引用」——两句话说的是同一件事。
				found = true
				target, ok := c.resolvePath(ref, aliases)
				if !ok {
					problems = append(problems, d.name+"：出处表的文件不存在："+ref)
					continue
				}
				src, err := os.ReadFile(target)
				if err != nil {
					problems = append(problems, "读不了 "+target)
					continue
				}
				srcLines := strings.Split(string(src), "\n")
				a, _ := strconv.Atoi(from)
				b := a
				if to != "" {
					b, _ = strconv.Atoi(to)
				}
				if a < 1 || b < a || b > len(srcLines) {
					problems = append(problems, fmt.Sprintf("%s：出处行号越界：%s:%s-%s（该文件 %d 行）", d.name, ref, from, to, len(srcLines)))
					continue
				}
				if !strings.Contains(norm(strings.Join(srcLines[a-1:b], " ")), norm(quote)) {
					problems = append(problems, fmt.Sprintf("%s：出处对不上：%s:%s-%s 里没有 %q", d.name, ref, from, to, quote))
					continue
				}
				c.cites++
			}
			if !found {
				problems = append(problems, d.name+"：出处表的这一行没有可验的 `file:line「原话」`："+strings.TrimSpace(left))
			}
		}
	}
	return problems
}

// splitList 把逗号分隔的开关拆开，顺手去掉空白与空项。
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// checkMakeTargets：make help 是自述。help 里列的每个目标都得真存在，
// Makefile 里每个目标也都得在 help 里露一行——除非写进 `# INTERNAL:` 那一行。
// 不验这一条，help 迟早变成一份没人维护的旧菜单。
func (c *checker) checkMakeTargets() []string {
	raw, err := os.ReadFile(filepath.Join(c.root, "Makefile"))
	if err != nil {
		return []string{"读不到 Makefile：" + err.Error()}
	}
	mk := string(raw)

	targets := map[string]bool{}
	for _, m := range targetLineRe.FindAllStringSubmatch(mk, -1) {
		targets[m[1]] = true
	}
	if len(targets) == 0 {
		return []string{"Makefile 里一个目标都没找到"}
	}

	internal := map[string]bool{}
	if blk := internalRe.FindStringSubmatch(mk); blk != nil {
		for _, n := range strings.FieldsFunc(blk[1], func(r rune) bool {
			return r == ',' || r == ' ' || r == '\u3001'
		}) {
			internal[n] = true
		}
	}

	blk := helpBlockRe.FindStringSubmatch(mk)
	if blk == nil {
		return []string{"Makefile 里找不到 define HELP_TEXT 块"}
	}
	listed := map[string]bool{}
	for _, l := range strings.Split(blk[1], "\n") {
		if m := helpEntryRe.FindStringSubmatch(l); m != nil {
			listed[m[1]] = true
		}
	}

	var problems []string
	for _, t := range sortedKeys(targets) {
		c.targets++
		if t == "help" || internal[t] {
			continue
		}
		if !listed[t] {
			problems = append(problems, "make 目标没进 help："+t+"（help 是菜单，新目标要露一行）")
		}
	}
	for _, t := range sortedKeys(listed) {
		if !targets[t] {
			problems = append(problems, "help 里列的目标不存在："+t)
		}
	}
	return problems
}

func sortedKeys(m map[string]bool) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func parseAliases(lines []string) map[string]string {
	m := map[string]string{}
	for _, l := range lines {
		if g := aliasRe.FindStringSubmatch(strings.TrimSpace(l)); g != nil && strings.HasSuffix(g[1], ".md") {
			m[g[1]] = g[2]
		}
	}
	return m
}

// resolvePath 先按仓库根，再按 third_party/mygo（文中 `docs/ui/...` 那类写法是相对 MyGo 的）。
func (c *checker) resolvePath(p string, aliases map[string]string) (string, bool) {
	if full, ok := aliases[p]; ok {
		p = full
	}
	p = filepath.FromSlash(p)
	for _, base := range []string{c.root, c.mygo} {
		if cand := filepath.Join(base, p); exists(cand) {
			return cand, true
		}
	}
	return "", false
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func isRuntime(p string) bool {
	q := filepath.ToSlash(p)
	for _, d := range runtimeDirs {
		if strings.HasPrefix(q, d) {
			return true
		}
	}
	return false
}

// projectPath 只对仓库自己的路径负责。第一段不在名单里的是 import 路径或别人的路径。
func projectPath(p string) bool {
	switch strings.SplitN(filepath.ToSlash(p), "/", 2)[0] {
	case "internal", "third_party", "doc", "docs", "tools", "locales", "resources", "build",
		"cmd", ".agents", ".github", ".githooks", ".tmp", ".mygo":
		return true
	}
	return false
}

func (c *checker) hasSymbol(pkg, name string) (bool, error) {
	if c.syms == nil {
		c.syms = map[string]map[string]bool{}
	}
	if set, ok := c.syms[pkg]; ok {
		return set[name], nil
	}
	dirs := map[string]string{
		"mygo": c.mygo, "ui": filepath.Join(c.mygo, "ui"), "i18n": filepath.Join(c.mygo, "i18n"),
		"transfer": filepath.Join(c.mygo, "transfer"), "audio": filepath.Join(c.mygo, "audio"),
		"media": filepath.Join(c.mygo, "media"), "scene": filepath.Join(c.mygo, "scene"),
		"ffi": filepath.Join(c.mygo, "ffi"), "video": filepath.Join(c.mygo, "plugins", "video"),
		"glass": filepath.Join(c.mygo, "plugins", "glass"), "updater": filepath.Join(c.mygo, "plugins", "updater"),
	}
	dir, known := dirs[pkg]
	if !known {
		return true, nil // 不认识的包前缀不归这里管
	}
	set, err := exportedNames(dir)
	if err != nil {
		return false, err
	}
	c.syms[pkg] = set
	return set[name], nil
}

// exportedNames 用 AST 扫一个包顶层导出的类型/函数/变量/常量：快，且不要求包能构建。
func exportedNames(dir string) (map[string]bool, error) {
	set := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			switch v := d.(type) {
			case *ast.FuncDecl:
				if v.Recv == nil && v.Name.IsExported() {
					set[v.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, s := range v.Specs {
					switch sp := s.(type) {
					case *ast.TypeSpec:
						if sp.Name.IsExported() {
							set[sp.Name.Name] = true
						}
					case *ast.ValueSpec:
						for _, n := range sp.Names {
							if n.IsExported() {
								set[n.Name] = true
							}
						}
					}
				}
			}
		}
	}
	return set, nil
}

// stripFences 去掉 ``` 围起来的代码块：那里是示例命令，不是路径声明。
func stripFences(s string) string {
	var b strings.Builder
	in := false
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			in = !in
			continue
		}
		if !in {
			b.WriteString(l)
			b.WriteString("\n")
		}
	}
	return b.String()
}

// norm 去掉反引号、星号、各种引号和所有空白——跨行折行的同一句话（尤其中文）也能对上。
func norm(s string) string {
	r := strings.NewReplacer("`", "", "*", "", "\u2019", "'", "\u2018", "'", "\u201c", "\"", "\u201d", "\"")
	return strings.Map(func(c rune) rune {
		if unicode.IsSpace(c) {
			return -1
		}
		return c
	}, r.Replace(s))
}
