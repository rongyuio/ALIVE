package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"alive/internal/appdir"
	"alive/internal/live"
)

// authTestDir 指向临时配置目录，并把包级写盘水位放回 0。
//
// 同一进程里别的用例可能把 stateWriteSeq 抬过，新 App 的 stateSaveSeq 从 0
// 起会被当成旧快照丢掉。
func authTestDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := appdir.Init(); err != nil {
		t.Skipf("拿不到配置目录：%v", err)
	}
	full := appdir.User()
	if err := os.MkdirAll(full, 0o755); err != nil {
		t.Skipf("建不了目录：%v", err)
	}
	stateMu.Lock()
	stateWriteSeq = 0
	stateMu.Unlock()
	return full
}

// 登录态随 state.json 落盘：只置了 auth 的 dirty 也要拍出快照，重启后能恢复。
func TestStateRoundTripSavesAndRestoresAuth(t *testing.T) {
	authTestDir(t)
	want := live.AuthSession{Cookies: "cookie-b", UID: "1", Name: "B站用户", Avatar: "https://a", RefreshToken: "rt"}

	a := newApp()
	a.auth.SaveAuthSession(live.Bilibili, want)
	a.FlushState()

	fresh := newApp()
	fresh.restore()
	got, ok := fresh.auth.LoadAuthSession(live.Bilibili)
	if !ok {
		t.Fatal("重启后没从 state.json 恢复登录态")
	}
	if got != want {
		t.Error("重启后恢复的登录态和保存的不一致")
	}
}

// 旧版按平台分的 <platform>.json 并进 state.json，写成功才删旧文件。
func TestLegacyAuthFilesFoldIntoState(t *testing.T) {
	dir := authTestDir(t)
	legacy := filepath.Join(dir, "bilibili.json")
	raw, err := json.Marshal(live.AuthSession{Cookies: "old-cookie", UID: "9", Name: "旧用户"})
	if err != nil {
		t.Fatalf("序列化旧会话失败：%v", err)
	}
	if err := os.WriteFile(legacy, raw, 0o600); err != nil {
		t.Fatalf("写旧会话文件失败：%v", err)
	}

	a := newApp()
	a.restore()
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("并进 state.json 之后旧会话文件应当删掉")
	}
	if got, ok := a.auth.LoadAuthSession(live.Bilibili); !ok || got.Name != "旧用户" {
		t.Fatal("旧会话没有并进 auth 表")
	}

	fresh := newApp()
	fresh.restore()
	if got, ok := fresh.auth.LoadAuthSession(live.Bilibili); !ok || got.Name != "旧用户" {
		t.Fatal("重启后旧会话没从 state.json 恢复")
	}
}

// state.json 里已经有该平台的登录态时，旧会话文件不能盖掉它。
func TestLegacyAuthDoesNotOverwriteStateAuth(t *testing.T) {
	dir := authTestDir(t)
	inState := live.AuthSession{Cookies: "new-cookie", Name: "新用户"}
	body, err := json.Marshal(persisted{Auth: map[string]live.AuthSession{"bilibili": inState}})
	if err != nil {
		t.Fatalf("序列化 state.json 失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), body, 0o644); err != nil {
		t.Fatalf("写 state.json 失败：%v", err)
	}
	legacyRaw, err := json.Marshal(live.AuthSession{Cookies: "old-cookie", Name: "旧用户"})
	if err != nil {
		t.Fatalf("序列化旧会话失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bilibili.json"), legacyRaw, 0o600); err != nil {
		t.Fatalf("写旧会话文件失败：%v", err)
	}

	a := newApp()
	a.restore()
	got, ok := a.auth.LoadAuthSession(live.Bilibili)
	if !ok || got != inState {
		t.Fatal("state.json 里的登录态被旧会话文件盖掉了")
	}
	if _, err := os.Stat(filepath.Join(dir, "bilibili.json")); !os.IsNotExist(err) {
		t.Fatal("state.json 已有登录态时，旧会话文件应当清掉")
	}
}

// 导出文件带上登录态，导入后写进本机并立刻应用到已绑定的登录入口；
// 同一份文件再导一次计划为空。
func TestConfigExportImportCarriesAuth(t *testing.T) {
	authTestDir(t)
	sess := live.AuthSession{Cookies: "cookie-b", UID: "1", Name: "B站用户", Avatar: "https://a", RefreshToken: "rt"}
	src := newApp()
	src.auth.SaveAuthSession(live.Bilibili, sess)

	data, err := json.Marshal(src.buildConfigFile())
	if err != nil {
		t.Fatalf("序列化导出配置失败：%v", err)
	}
	parsed, err := parseConfigFile(data)
	if err != nil {
		t.Fatalf("读回自己导出的文件失败：%v", err)
	}
	if parsed.Auth["bilibili"] != sess {
		t.Fatal("导出的配置没带上 B站登录态")
	}

	dst := newApp()
	bound := &fakeAuth{platform: live.Bilibili}
	dst.authLive[live.Bilibili] = bound
	plan := dst.planImport("snap.json", parsed)
	if len(plan.Auth) != 1 {
		t.Fatal("导入计划里没有列出要覆盖的登录态")
	}
	if !slices.Contains(plan.Overwrites, "登录态 B站") {
		t.Fatalf("导入预览没列出登录态覆盖项：%v", plan.Overwrites)
	}
	dst.setSyncPlan(&plan)
	dst.confirmImport()

	got, ok := dst.auth.LoadAuthSession(live.Bilibili)
	if !ok || got != sess {
		t.Fatal("确认导入后登录态没有写进本机")
	}
	if len(bound.applied) != 1 || bound.applied[0] != sess {
		t.Fatal("确认导入后没有把登录态应用到已绑定的登录入口")
	}

	if again := dst.planImport("snap.json", parsed); !again.empty() || len(again.Auth) != 0 {
		t.Fatalf("同一份文件再导一次还会改动：%s %v", again.Adds, again.Overwrites)
	}
}

// 陌生平台名和空 cookie 都是坏条目：导入和恢复都跳过。
func TestInvalidAuthEntriesAreSkipped(t *testing.T) {
	a := newApp()
	bad := configFile{Auth: map[string]live.AuthSession{
		"unknown":  {Cookies: "x"},
		"bilibili": {},
	}}
	p := a.planImport("bad.json", bad)
	if len(p.Auth) != 0 || len(p.Overwrites) != 0 {
		t.Fatalf("坏条目进了导入计划：%v", p.Overwrites)
	}
	a.applyImportPlan(p)
	if got := a.auth.snapshot(); len(got) != 0 {
		t.Fatal("坏条目被写进了 auth 表")
	}

	a.auth.restore(map[string]live.AuthSession{
		"unknown":  {Cookies: "x"},
		"bilibili": {},
	})
	if got := a.auth.snapshot(); len(got) != 0 {
		t.Fatal("恢复时没跳过陌生平台或空 cookie 的条目")
	}
}
