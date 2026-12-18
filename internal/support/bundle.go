// Package support 收集诊断证据：日志、最近事件、崩溃现场、环境指纹和指标。
//
// 它只打包已经脱敏的产物，绝不读取 state.json（登录态也在里面）。support bundle
// 是给用户/支持人员的一份 zip：解开就能看到 run、构建、指标和原始日志。
package support

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"alive/internal/diag"
	"alive/internal/metrics"
)

// Options 是一次打包的输入。
type Options struct {
	Out     string
	LogDir  string
	Meta    map[string]any
	KeepRun int // 保留最近几次运行的 alive-*.log；默认 3
}

// sanitizeMeta 把 meta 里所有字符串过一遍 diag.Sanitize。
//
// meta 会带日志目录等绝对路径（`C:\Users\<名>\AppData\...`），它必须和日志
// 正文走同一条脱敏出口：否则同一份包里日志里的用户名是 `***`、meta.json 里
// 却是明文，而这份 zip 正是要发给支持人员的。
func sanitizeMeta(v any) any {
	switch x := v.(type) {
	case string:
		return diag.Sanitize(x)
	case map[string]any:
		for k, e := range x {
			x[k] = sanitizeMeta(e)
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = sanitizeMeta(e)
		}
		return x
	case []string:
		for i, e := range x {
			x[i] = diag.Sanitize(e)
		}
		return x
	default:
		return v
	}
}

// Bundle 把日志目录里的证据打成一个 zip，返回输出路径。
//
// 输出文件的收尾只在这一处：create 之后由一个 defer 负责关闭，失败时连文件
// 一起删掉，中途每一步只管往回返错。半个包没有中央目录，打不开，而它又躺在
// 日志目录里、名字还叫 bundle-*.zip——下次打开面板会被当成一份导出成功的
// 产物列出来，用户点开的却是坏文件。
func Bundle(opts Options) (out string, err error) {
	if opts.Out == "" {
		return "", fmt.Errorf("没有输出路径")
	}
	if opts.LogDir == "" {
		return "", fmt.Errorf("没有日志目录")
	}
	keepRun := opts.KeepRun
	if keepRun <= 0 {
		keepRun = 3
	}

	files, err := collect(opts.LogDir, keepRun)
	if err != nil {
		return "", err
	}

	meta := map[string]any{}
	maps.Copy(meta, opts.Meta)
	meta["generated_at"] = time.Now().Format(time.RFC3339)
	meta["log_dir"] = opts.LogDir
	meta["metrics"] = metrics.Snapshot()
	names := make([]string, 0, len(files))
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil {
			names = append(names, fmt.Sprintf("%s\t%d", filepath.Base(f), fi.Size()))
		}
	}
	meta["files"] = names

	metaJSON, err := json.MarshalIndent(sanitizeMeta(meta), "", "  ")
	if err != nil {
		return "", err
	}
	manifest := strings.Join(names, "\n") + "\n"

	f, err := os.Create(opts.Out)
	if err != nil {
		return "", err
	}
	defer func() {
		// 收尾失败和写包失败是一回事：盘上那份都不完整。Windows 上不关闭
		// 句柄删不掉文件，所以先关再删。
		if cerr := f.Close(); cerr != nil && err == nil {
			err, out = cerr, ""
		}
		if err != nil {
			_ = os.Remove(opts.Out)
		}
	}()
	zw := zip.NewWriter(f)
	if err = addBytes(zw, "meta.json", metaJSON); err != nil {
		return "", err
	}
	if err = addBytes(zw, "manifest.txt", []byte(manifest)); err != nil {
		return "", err
	}
	for _, path := range files {
		if err = addFile(zw, path); err != nil {
			return "", err
		}
	}
	if err = zw.Close(); err != nil {
		return "", err
	}
	return opts.Out, nil
}

// collect 选最近几次运行的产物：同一次运行的文件要么都进包，要么都不进。
//
// 覆盖哪几次运行由主日志决定，其余类别只补属于这几次的现场。按类别各自截断
// 的话，包里会出现「主日志是这次、崩溃现场是四次之前」这种没法配对的组合，
// 而支持包唯一要回答的问题就是「那次运行出了什么」。本机自用的产物（自己
// 导出的诊断包）和旧版本遗留的命名都不进包。
func collect(dir string, keepRun int) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	type entryGroup struct {
		run   string
		loose bool // 跨运行的整名产物，不受覆盖范围限制
		mod   time.Time
		paths []string
	}
	// 先认主日志：覆盖哪几次运行由它决定。带 RunPrefixed 的产物（hang、cpu
	// profile）名字里那一段是「run 再加一段」，得等主日志的 run 都认出来之后
	// 才能归队——所以分两趟走。
	known := map[string]bool{}
	type candidate struct {
		a    *diag.Artifact
		run  string
		name string
		info os.FileInfo
	}
	var files []candidate
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		a, run := diag.ArtifactOf(name)
		if a == nil || a.Local || a.Obsolete {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if a.Kind == "run" && run != "" {
			known[run] = true
		}
		files = append(files, candidate{a: a, run: run, name: name, info: info})
	}
	byKind := map[string][]*entryGroup{}
	for _, f := range files {
		run := f.run
		if f.a.RunPrefixed {
			run = prefixedRun(run, known)
		}
		var g *entryGroup
		for _, c := range byKind[f.a.Kind] {
			if c.run == run {
				g = c
				break
			}
		}
		if g == nil {
			g = &entryGroup{run: run}
			if run == "" {
				g.loose, g.run = true, f.name
			}
			byKind[f.a.Kind] = append(byKind[f.a.Kind], g)
		}
		g.paths = append(g.paths, filepath.Join(dir, f.name))
		if f.info.ModTime().After(g.mod) {
			g.mod = f.info.ModTime()
		}
	}

	runs := byKind["run"]
	sort.Slice(runs, func(i, j int) bool { return runs[i].mod.After(runs[j].mod) })
	kept := make(map[string]bool, len(runs))
	var out []string
	for i, g := range runs {
		if i >= keepRun {
			break
		}
		kept[g.run] = true
		out = append(out, g.paths...)
	}
	for kind, list := range byKind {
		if kind == "run" {
			continue
		}
		for _, g := range list {
			if g.loose || kept[g.run] {
				out = append(out, g.paths...)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// prefixedRun 从「run 再加一段」的名字里认出 run：取已知 run 里最长的那个
// 前缀。run 之间可能互为前缀（同一秒里多开的那几次），短的那个会把长的抢走，
// 所以按长度取最长。都对不上就原样返回，那个文件自成一组、不会进包。
func prefixedRun(segment string, known map[string]bool) string {
	best := ""
	for run := range known {
		if len(run) <= len(best) || !strings.HasPrefix(segment, run+"-") {
			continue
		}
		best = run
	}
	if best != "" {
		return best
	}
	return segment
}

func addBytes(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func addFile(zw *zip.Writer, path string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	h, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	h.Name = filepath.Base(path)
	h.Method = zip.Deflate
	w, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, src)
	return err
}
