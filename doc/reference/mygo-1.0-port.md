# MyGo 1.0 移植计划

框架侧已完成（提交 `5af5538`，分支 `chore/mygo-1.0`）：`third_party/mygo` 升到
`v1.0.0-beta.13`，四方补丁全部重放，框架自身 `go build ./...` 与
`plugins/video` 测试绿。应用侧是另一件事：`internal/ui` 20,811 行仍是即时模式，
`go build` 报 499 处，`migrate-ui` 留了 802 个 TODO。

这份文件是那 802 处的施工顺序。`go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 migrate-ui .`
随时可以用来看还剩多少。

## 为什么不能一次机械改完

1.0 的视图体只跑一次。即时模式里「每帧重建整棵树」既是布局手段，也是状态刷新
手段；retained 里这两件事分开了：

| 即时模式的做法 | 1.0 的对应物 |
|---|---|
| 结构体字段每帧被读一次 | `ui.Signal`，只有读了它的绑定会重算 |
| `if 字段 { … } else { … }` 每帧重判 | `ui.Show` / `ui.Dynamic` |
| `for _, x := range 字段` 每帧重建行 | `ui.For(items, key, row)` |
| `.Hovered()` 读回来自己上色 | `s.Hover(s.Background(…))`，引擎管，视图不参与 |
| `.Clicked()` 后置位字段 | `.OnClick(fn)` |
| `win.Update(func(){…})` 后靠下一帧重建 | 改 signal，读了它的地方自己更新 |

所以「把 `.Background(x)` 改成 `.Style(s.Background(x))`」只是编译层面的一半；
真正的活是把字段搬进 signal，把 `if`/`for` 搬进 `Show`/`For`。这两件事都发生在
同一批文件里，分两次做等于同一段代码改两遍。

## 施工顺序

每一段都以「这一段跑通」为界，不按文件数切。跑通 = `go build ./...` 通过，且这一段
涉及的页面在 `ui.Tester` 下渲染出的截图与移植前一致（先把基线存进 `.tmp/baseline/`）。

### 第 0 段：状态层（`internal/ui/signals.go`，新增）

把 `App` 上被视图读的字段分成三类，一次分完，后面每段只往里加：

- **真状态**：视图要跟着变的（当前平台、选中分区、列表、加载标志、焦点房间、
  各种面板的开关）→ `*ui.Signal[T]` / `*ui.SignalFunc`。
- **常量配置**：一个进程只改一次（`LiveMode`、`drawnMenus`、`DefaultVolume`、
  各种路径与开关）→ 留在结构体上，视图直接读。
- **测试接缝**：`backdropSource` 这类只在测试里换的函数 → 留包级变量。

分完写一份字段表进这一节，后续每段照表搬，不再逐处判断。

### 第 1 段：样式与交互原语（`hover.go`、`press.go`、`spinner.go`）

这一段删代码。`hover.go` 六个函数的存在理由（按 key 存颜色动画）在 1.0 里由
`s.Hover`/`s.Pressed` 承担，79 处 `.Hovered()` 读可以直接消失：

```go
// 现在
if btn.Hovered() { btn.Background(theme.FillTertiary) } else { btn.Background(theme.FillSecondary) }
// 1.0
btn.Style(s.Background(theme.FillSecondary), s.Hover(s.Background(theme.FillTertiary)))
```

`spinner` 的 `el.Loop` 换成 `ui.OnFrame` 改一个 `*ui.Signal[float32]`，Draw 里
`p.RepaintNext()` 或读那个 signal。

### 第 2 段：外壳（`home.go` 的 `Shell`/`Navbar`、`shell_keys.go`、`pages.go`）

照 `q` 先啃外壳的顺序。`Shell` 现在每帧做一串边沿收尾（`tickActivity`、
`tickSurface`、`applyPresent`…），1.0 里这些是 `ui.Effect` 或 `ui.Watch`：

- 读一个 signal 并做副作用的（`tickLeavePlayer`）→ `ui.Watch(src.Get, apply)`。
- 一次性登记的（`ui.Shortcut`、`ui.OnFrame`）→ 在视图体里调一次即可。
- 纯推导每帧求值的（`applyPresent`）→ `ui.Effect` 包住，或改成 memo。

`c.Shortcut(mods, key)` 一律换成 `ui.Shortcut(mods, key, fn)`；
`ShortcutRepeated()` 在回调里仍然有效（框架在派发前设 `e.repeat`）。

`Router` 从 `ui.NewRouter` 建好后挂到信号上，页面切换用 `ui.Show(route.Get, …)`。

### 第 3 段：首页与卡片（`home.go` 余下、`card.go`、`category_bar.go`）

94 + 30 + 84 个 TODO。列表从 `ListState` 换成 `ui.List(items, key, row)`；
分区栏的 hover/选中用 `s.Hover` + `s.When`。

### 第 4 段：播放页与观测墙（`player.go`、`player_media.go`、`watch.go`、`surface_motion.go`）

69 + 49 个 TODO，也是唯一有原生表面（`ui.VideoPlayer`）的地方。`ui.NewEngineVideoPlayer`
的签名没变，`p.Engine()`（本地补丁）跟着 `p.eng` 字段改过一次，已在框架侧对齐。

### 第 5 段：浮层与面板（`auth_panel`、`danmu_*`、`sync_panel`、`shortcuts_overlay`、
`diagnostics_panel`、`palette_panel`、`search_overlay`、`tag_input`、`color_view`、
`media_panel`、`danmu_text`、`follows_page`、`island`、`nav_motion`、`theme_transition`）

`PopoverBase(anchor, open, fn)` 的 `open` 收 `*ui.Signal[bool]`，`TextInputBase`/
`SliderBase`/`SwitchBase` 同理：这些控件的指针参数一次性换成 signal，浮层的
`Esc` 消费顺序由框架保证（`OverlayShortcut` 没了，改在 `ui.Shortcut` 的注册序里）。

### 第 6 段：测试

43 个 `_test.go`、66 处 `ui.Tester`。1.0 的 `Tester` 换了 API（`Frame()` 之后
`Image()`、`Advance(d)`、`Untracked()`），逐文件改；改完在每个 UI 测试末尾断言
`len(tt.Untracked()) == 0`，这是漏读 signal 的静态判据之外的第二道。

## 判据

`make check` 绿。其中 `vet` 里的 `go tool mygo vet .` 是 1.0 专属的静态检查
（视图外读 signal、handler 里建元素、`Draw` 读 signal 等），它红了就是移植没做完。

## 已知的坑

- v1.0 的 `App.Run` 不再替应用写 `crash.log`，`applog.InstallCrash` 仍挂在
  `App.WhenReady` 上，不用改。
- `ui.DecodeBitmap` 不再解 WebP/BMP：B 站图床的 `.webp` 已由
  `internal/images` 的 `normalizeURL` 换成 `.jpg`，不受影响。
- `s.Palette.X.Mix(…)` 会按黑色混：`theme` 包里没有对 Palette 令牌调 `Mix` 的地方，
  改完 `theme` 包要再核一遍。
- `ui.Matrix` 零值塌平面：应用里没有直接建 `ui.Matrix` 的地方。
