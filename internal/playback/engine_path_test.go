package playback

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// 声明要能被解析，而且要指向一个真实存在的平台文件。
//
// 这是「库从哪来」唯一的判据：`mygo build` 照它下库、校验、装进资源，运行时
// ffi 照它的文件名去找。写错一个字段的后果是打包时才发现，这条把它拉到测试里。
func TestManifestDeclaresLibmpv(t *testing.T) {
	var m struct {
		Libraries []struct {
			Name  string `json:"name"`
			Files map[string]struct {
				Name   string `json:"name"`
				URL    string `json:"url"`
				SHA256 string `json:"sha256"`
			} `json:"files"`
		} `json:"libraries"`
	}
	if err := json.Unmarshal(mpvManifest, &m); err != nil {
		t.Fatalf("mygo-plugin.json 解析不了：%v", err)
	}

	var found bool
	for _, l := range m.Libraries {
		if l.Name != "mpv" {
			continue
		}
		found = true
		f, ok := l.Files["windows-amd64"]
		if !ok {
			t.Fatalf("声明里没有 windows-amd64：这个项目只发这一个平台")
		}
		if f.Name != "libmpv-2.dll" {
			t.Errorf("文件名是 %q：必须是 mpv 自己的 libmpv-2.dll", f.Name)
		}
		if len(f.URL) < 8 || f.URL[:8] != "https://" {
			t.Errorf("url 是 %q：必须是没有查询串的 https 地址", f.URL)
		}
		sum, err := hex.DecodeString(f.SHA256)
		if err != nil || len(sum) != 32 {
			t.Errorf("sha256 是 %q：必须是 64 位十六进制", f.SHA256)
		}
	}
	if !found {
		t.Fatalf("声明里没有名为 mpv 的库：ffi.New 找的就是这个名字")
	}
}

// MYGO_NATIVE_MPV 是文档给的唯一覆盖入口（排障、测试）。
//
// 判据落在「它赢过其它所有位置」：给一个临时文件，返回的就必须是它。
func TestLibraryPathHonorsNativeEnv(t *testing.T) {
	p := filepath.Join(t.TempDir(), "libmpv-2.dll")
	if err := os.WriteFile(p, []byte("not a real dll"), 0o644); err != nil {
		t.Fatalf("建临时文件失败：%v", err)
	}
	t.Setenv("MYGO_NATIVE_MPV", p)

	got, err := libraryPath()
	if err != nil {
		t.Fatalf("libraryPath 失败：%v", err)
	}
	want, err := filepath.Abs(p)
	if err != nil {
		t.Fatalf("临时路径解不开：%v", err)
	}
	if got != want {
		t.Errorf("拿到的是 %s：MYGO_NATIVE_MPV 没有赢", got)
	}
}

// 没有覆盖变量时，库要么已经在本机（资源 / exe 旁边 / .mygo/native / 用户缓存），
// 要么这一跑就是没有。
//
// 不把它变成网络前置：缓存里有就核对文件名，没有就跳过。真正保证「打包一定带上」
// 的是 `make pack`，不是这条。
func TestLibraryPathFindsLocalLib(t *testing.T) {
	t.Setenv("MYGO_NATIVE_MPV", "")

	got, err := libraryPath()
	if err != nil {
		t.Skipf("这台机器上还没有 libmpv（跑一次 make pack 或 make dev 就会取）：%v", err)
	}
	if filepath.Base(got) != "libmpv-2.dll" {
		t.Errorf("拿到的是 %s：不是声明里那个文件名", got)
	}
	if _, err := os.Stat(got); err != nil {
		t.Errorf("返回了不存在的路径 %s：%v", got, err)
	}
}
