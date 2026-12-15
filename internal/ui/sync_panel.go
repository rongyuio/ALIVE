package ui

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// 数据同步面板的尺寸。
const (
	syncDialogW float32 = 520
	syncBtnH    float32 = 32
	syncTabH    float32 = 34
	// 页签行的几何：图标宽、图标与文字间距、左右 padding、页签间距。
	syncTabIcoW float32 = 14
	syncTabGap  float32 = 2
	syncTabPadH float32 = 14
)

// 面板里正在跑的动作。三个动作共用一个 SyncBusy 位（同一时刻只允许一个），
// 但按钮要知道忙的是不是自己：忙的那个转圈并显示进度，其余的只是禁用。
const (
	syncActExport  = "export"
	syncActImport  = "import"
	syncActProfile = "profile"
)

// openSyncPanel 打开面板，并清掉上一次留下的页签、预览和反馈。
func (a *App) openSyncPanel() {
	a.SyncOpen = true
	a.SyncTab = "export"
	a.SyncNotice = ""
	a.SyncError = ""
	a.SyncPath = ""
	a.SyncPlan = nil
	a.SyncCounts = a.configCounts()
	a.DiagGroups, a.DiagEmpty = nil, false
}

// syncOverlay 是顶栏「数据同步」的模态弹窗。
//
// 结构：标题行 + 导出 / 导入 / 诊断页签 + 内容区。导出页列本机条目并保存
// 成文件；导入页选完文件先列改动、确认后才落地。
func (a *App) syncOverlay() {
	// Modal 让窗口级快捷键等待：否则遮罩挡住指针，Space / F / M 仍会
	// 穿透到 Shell 末尾的 shellKeys，对背后正在播的那一路生效。
	// Esc 也由这一层自己消费，和 PopoverBase / DialogBase 的层级一致，
	// 不再依赖 handleEscape 恰好先看 SyncOpen。
	c := ui.Current()
	// TODO(mygo 1.0): .Padding(c.Theme().Space(5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bg := ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(s.RGBA(0, 0, 0, .18)), s.Align(s.Center), s.Padding(c.Theme().Space(5))).Modal().Label("关闭数据同步")
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if bg.Clicked() || bg.OverlayShortcut(0, ui.KeyEscape) {
		a.SyncOpen = false
		a.SyncPlan = nil
	}

	bg.Children(func() {
		ui.Box().Style(s.Grow(1))
		// TODO(mygo 1.0): .Padding(c.Theme().Space(5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(c.Theme().Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		panel := ui.Column().Style(s.Width(syncDialogW), s.Radius(theme.RadiusMD), s.Padding(c.Theme().Space(5)), s.Gap(c.Theme().Space(3)), s.Background(theme.BgElevated), s.BorderWidth(1), s.BorderColor(theme.Border), s.Shadow(s.BoxShadow{X:

		// --shadow-lg：0 38px 72px -30px rgba(0,0,0,.85)
		0, Y: 38, Blur: 72, Spread: -30, Color: theme.ShadowModal}, s.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: 0, Color: theme.ShadowContact})).Label("数据同步")

		// 点面板本身不该把它关掉
		// TODO(mygo 1.0): this handler changes a.SyncOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		panel.OnClick(func() {
			a.SyncOpen = true
		})
		panel.Children(func() {
			a.syncHeader()
			a.syncTabs()
			switch a.SyncTab {
			case "import":
				a.syncImportBody()
			case "diag":
				a.syncDiagBody()
			default:
				a.syncExportBody()
			}
		})
		ui.Box().Style(s.Grow(2))
	})
}

// syncHeader 是标题行：圆角图标块 + 标题 + 关闭键。
func (a *App) syncHeader() {
	ui.Row().Style(s.Padding(theme.Space4, theme.Space4, theme.Space2, theme.Space4), s.Gap(theme.Space3), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(32), s.Height(32), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Background(theme.AccentSoft)).Children(func() {
			ui.Icon(iconMonitorSmartphone).Style(s.FontSize(17), s.TextColor(theme.AccentInk))
		})

		ui.Text("数据同步").Style(s.FontSize(theme.TextMD), s.FontWeight(600), s.LetterSpacing(-0.01), s.TextColor(theme.TextPrimary), s.Grow(1))

		close := ui.Box().Style(s.Width(28), s.Height(28), s.Radius(theme.RadiusFull), s.Align(s.Center), s.Justify(s.Center), s.Background(theme.FillQuaternary), s.Cursor(s.CursorPointer)).Label("关闭")
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		close.Style(s.Background(hoverSurface(close, "sync-close-bg", close.Hovered(), theme.FillTertiary)))
		// TODO(mygo 1.0): this handler changes a.SyncOpen, a.SyncPlan, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		close.OnClick(func() {
			a.SyncOpen = false
			a.SyncPlan = nil
		})
		close.Children(func() {
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			col := hoverInk(close, "sync-close-ink", close.Hovered(), theme.TextTertiary, theme.TextPrimary)
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconX).Style(s.FontSize(16), s.TextColor(col))
		})
	})
}

// syncTabItem 是页签行里的一项。
type syncTabItem struct {
	id    string
	ico   *ui.SVG
	label string
}

// syncTabs 是导出 / 导入 / 诊断三枚页签。
//
// 和顶栏平台 tab、一二三级分区同一套语言（见 nav_motion.go）：一枚滑块停在
// 选中项下面，换页签时它滑过去，标签着色跟着弹簧走。旧实现是旧高亮瞬灭、
// 新高亮瞬亮，位置关系断了，看一眼还以为没切。
func (a *App) syncTabs() {
	tabs := []syncTabItem{
		{"export", iconUpload, "导出"},
		{"import", iconDownload, "导入"},
		{"diag", iconActivity, "诊断"},
	}

	// 页签宽度按内容量：图标 + 间距 + 文字 + 左右 padding。三枚都是两字，
	// 但量一次比重写一个「正好等于」的常数更稳——换文案时不用回来改数。
	box := rowBox{x: make([]float32, len(tabs)), w: make([]float32, len(tabs))}
	var x float32
	for i, t := range tabs {
		w := syncTabIcoW + 5 + textWidth(t.label, theme.TextXS, 600) + 2*syncTabPadH
		box.x[i], box.w[i] = x, w
		x += w + syncTabGap
	}
	selected := 0
	for i, t := range tabs {
		if t.id == a.SyncTab {
			selected = i
			break
		}
	}

	ui.Row().Style(s.Padding(0, theme.Space4, 0, theme.Space4)).Children(func() {
		ui.Row().Style(s.Padding(3, 3, 3, 3), s.Radius(theme.RadiusFull), s.Background(theme.FillQuaternary)).Children(func() {
			// TODO(mygo 1.0): .Width(box.last()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(box.last()), s.Height(syncTabH)).Children(func() {
				// 滑块先画、压在 tab 下面：位置关系连续，眼睛跟着一枚东西走。
				slider("sync-tab", box, selected, syncTabH, theme.RadiusFull, theme.Accent)
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.ZIndex(1), s.Gap(syncTabGap)).Children(func() {
					for i, t := range tabs {
						a.syncTab(t, box.w[i], i == selected)
					}
				})
			})
		})
	})
}

// syncTab 是一枚页签。切换时清掉上一页的反馈和待确认的导入，免得旧提示
// 或旧预览跟着串页。
func (a *App) syncTab(t syncTabItem, w float32, active bool) {
	tab := ui.Box().Style(s.Width(w), s.Height(syncTabH), s.Radius(theme.RadiusFull), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).Label(t.label)
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if tab.Clicked() && !active {
		a.SyncTab = t.id
		a.SyncNotice = ""
		a.SyncError = ""
		a.SyncPath = ""
		a.SyncPlan = nil
		if t.id == "diag" {
			a.DiagGroups, a.DiagEmpty = diagnosticGroups()
		}
	}

	tab.Children(func() {
		rest, on := theme.TextTertiary, theme.TextPrimary
		if active {
			rest, on = theme.AccentText, theme.AccentText
		}
		// 着色只在这一处动一次：hoverInk 里那条弹簧已经把颜色算出来了，
		// 图标和文字直接吃结果。以前它们各自又对 col 跑了一遍 AnimateColor，
		// 于是换页签时颜色要过两层弹簧——第一层还没走完，第二层的目标已经在
		// 动，看着比平台 tab 慢半拍还发飘。平台 tab 那边一直是单层的
		// （home.go:1498「col := hoverInk(...)」→ TextColor(col)）。
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		col := hoverInk(tab, "sync-tab-ink-"+t.id, tab.Hovered(), rest, on)
		ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(t.ico).Style(s.FontSize(syncTabIcoW), s.TextColor(col))
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			txt := ui.Text(t.label).Style(s.FontSize(theme.TextXS), s.TextColor(col))
			if active {
				// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
				txt.Style(s.FontWeight(600))
			} else {
				// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
				txt.Style(s.FontWeight(500))
			}
		})
	})
}

// syncExportBody 是导出页签：本机条目数 + 保存文件。
func (a *App) syncExportBody() {
	ui.Column().Style(s.Padding(theme.Space3, theme.Space4, theme.Space4, theme.Space4), s.Gap(theme.Space3)).Children(func() {
		a.syncSnapshot()
		a.syncFeedback()
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			a.syncButton(syncActExport, iconUpload, "保存到文件", true, a.exportConfig, nil)
		})
	})
}

// syncImportBody 是导入页签：没选文件时只有一个入口；选完先列改动，
// 确认才写进本机。
func (a *App) syncImportBody() {
	ui.Column().Style(s.Padding(theme.Space3, theme.Space4, theme.Space4, theme.Space4), s.Gap(theme.Space3)).Children(func() {
		plan := a.SyncPlan
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if plan == nil {
			a.syncFeedback()
			// 没有待导入的文件时，页面只有一个入口。不摆空状态的图标框和
			// 「尚未选择文件」：这张面孔里唯一的动作就是下面那颗按钮，
			// 再来一块灰底框加一句它自己的说明，全是废话。
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Padding(theme.Space2, 0, theme.Space1, 0)).
				Children(func() {
					a.syncButton(syncActImport, iconDownload, "选择文件", true, a.pickImportFile, nil)
				})
			return
		}

		a.syncPlanCard(plan)
		ui.Row().Style(s.Gap(theme.Space2), s.Justify(s.End)).Children(func() {
			a.syncButton(syncActImport, iconDownload, "重新选择", false, a.pickImportFile, nil)
			a.syncButton(syncActImport, iconX, "取消", false, a.cancelImport, nil)
			if !plan.empty() {
				a.syncButton(syncActImport, iconCheck, "确认导入", true, a.confirmImport, nil)
			}
		})
	})
}

// syncSnapshot 是导出页上的本机条目数：用户要知道这份文件里有多少东西。
func (a *App) syncSnapshot() {
	items := []struct {
		n     int
		label string
	}{
		{a.SyncCounts.Follows, "关注"},
		{a.SyncCounts.Subs, "订阅"},
		{a.SyncCounts.Watch, "观测墙"},
		{a.SyncCounts.Filters, "屏蔽词"},
	}
	ui.Row().Style(s.Height(64), s.Radius(theme.RadiusMD), s.Background(theme.FillQuaternary), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, it := range items {
			if i > 0 {
				ui.Box().Style(s.Width(1), s.Height(28), s.Background(theme.Separator))
			}
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(2)).Children(func() {
				ui.Text(strconv.Itoa(it.n)).Style(s.FontSize(theme.TextLG), s.FontWeight(600), s.TextColor(theme.TextPrimary))
				ui.Text(it.label).Style(s.FontSize(theme.Text2XS), s.TextColor(theme.TextMeta))
			})
		}
	})
}

// syncPlanCard 是待确认导入的改动清单：文件名、新增概要、逐条覆盖项。
func (a *App) syncPlanCard(p *importPlan) {
	ui.Column().Style(s.Gap(theme.Space2), s.Padding(theme.Space3), s.Radius(theme.RadiusMD), s.Background(theme.FillQuaternary)).Children(func() {
		ui.Text(p.FileName).Style(s.FontSize(theme.TextSM), s.FontWeight(600), s.TextColor(theme.TextPrimary), s.SingleLine(true))

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.empty() {
			ui.Text("没有可导入的内容：这些数据本机已经有了").
				Style(s.FontSize(theme.TextXS), s.TextColor(theme.TextTertiary))
			return
		}
		if p.Adds != "" {
			syncChangeLine("新增", p.Adds, theme.SuccessInk)
		}
		for _, line := range p.Overwrites {
			syncChangeLine("覆盖", line, theme.DangerInk)
		}
	})
}

// syncChangeLine 是清单里的一行：左侧一枚短标签，右侧具体内容。
func syncChangeLine(tag, text string, tint s.Color) {
	ui.Row().Style(s.Gap(theme.Space2), s.Align(s.Start)).Children(func() {
		ui.Text(tag).Style(s.FontSize(theme.Text2XS), s.FontWeight(600), s.TextColor(tint), s.Width(24), s.SingleLine(true))
		ui.Text(text).Style(s.FontSize(theme.TextXS), s.TextColor(theme.TextSecondary), s.Grow(1))
	})
}

// syncFeedback 画上一次动作的结果。导出、导入两页共用，切换页签时清掉。
func (a *App) syncFeedback() {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.SyncError != "" {
		ui.Row().Style(s.Gap(6), s.Align(s.Start)).Children(func() {
			ui.Icon(iconAlert).Style(s.FontSize(14), s.TextColor(theme.DangerInk))
			ui.Text(a.SyncError).Style(s.FontSize(theme.TextXS), s.TextColor(theme.DangerInk), s.Grow(1))
		})
		return
	}
	if a.SyncNotice == "" {
		return
	}
	ui.Row().Style(s.Gap(8), s.Padding(8, 10, 8, 10), s.Radius(theme.RadiusMD), s.Background(theme.AccentSofter), s.BorderWidth(1), s.BorderColor(theme.AccentSoft), s.Align(s.Center)).Children(func() {
		ui.Icon(iconOkCircle).Style(s.FontSize(15), s.TextColor(theme.AccentInk))
		ui.Text(a.SyncNotice).Style(s.FontSize(theme.TextXS), s.TextColor(theme.TextSecondary), s.Grow(1))
	})
}

// syncHint 是诊断页签的一行灰色说明。
func (a *App) syncHint(text string) {
	ui.Text(text).Style(s.FontSize(theme.Text2XS), s.TextColor(theme.TextMeta))
}

// syncButton 是面板里的胶囊按钮：32 高、圆角 full、12px 半粗。
//
// primary 是 accent 底 + accent-text 字，其余是 fill-tertiary 底加描边。
// action 说明这枚按钮属于哪个动作：只有自己忙时图标才转、文字才换成进度；
// 别的动作忙时它同样禁用（同一时刻只跑一个），但保持原样——用户要能看出
// 「现在跑的是哪一件」。
//
// onBusy 非空表示这件动作忙的时候按钮不锁死，而是变成「停止」并调用它。
// 剖析要等 30 秒，用户点错了或者只想看个大概，必须能中途停。
func (a *App) syncButton(action string, ico *ui.SVG, label string, primary bool, on, onBusy func()) {
	mine := a.SyncBusy && a.SyncBusyAction == action
	stoppable := mine && onBusy != nil
	// Label 跟着屏幕文字走，但倒计时每秒变、ref 会跟着失效，所以停住态用
	// 固定前缀「停止剖析」，自动化按它点得到。
	btnLabel := label
	if stoppable {
		btnLabel = "停止剖析"
	}
	btn := ui.Box().Style(s.Height(syncBtnH), s.Padding(0, 14, 0, 14), s.Radius(theme.RadiusFull), s.Align(s.Center), s.Justify(s.Center)).Label(btnLabel)
	// 常态底色和悬停色一起算、一次赋值：Background 是赋值不是叠加，
	// 先写 Accent / FillTertiary、再被 hoverSurface 覆盖，会让同一个按钮
	// 忙碌时实心、空闲时透明（两种长相）。
	restBg, hoverBg := theme.FillTertiary, theme.FillSecondary
	if primary {
		restBg, hoverBg = theme.Accent, theme.AccentHover
	}
	if a.SyncBusy && !stoppable {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		btn.Style(s.Background(restBg))
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		btn.Style(ui.LiveOpacity(0.5)).Style(s.Cursor(s.CursorDefault))
	} else {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		btn.Style(s.Background(hoverSurfaceRest(btn, "sync-btn-bg", btn.Hovered(), restBg, hoverBg)))
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		btn.Style(s.Cursor(s.CursorPointer))
		if !primary {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			btn.Style(s.BorderWidth(1), s.BorderColor(theme.Border))
		}
		switch {
		case stoppable:
			btn.OnClick(func() {
				onBusy()
			})
		case !a.SyncBusy:
			btn.OnClick(func() {
				on()
			})
		}
	}

	// 剖析要 30 秒，转圈说明不了还剩多久；文字直接倒计时。时间取构建帧的
	// 时钟（c.Now()），Tester 才能用 Advance 把它推到想要的位置。
	text := label
	if stoppable {
		// 用挂钟，不用 c.Now()。ProfStarted 是在**回调里**用 time.Now() 存的，
		// 构建帧的时钟在 Tester 里跟它差几十年：left 恒被夹到 0，永远显示
		// 「停止剖析 · 0s」。倒计时是给人看的真实时间，两头都用挂钟才对。
		text = profileStopLabel(a.ProfStarted, time.Now())
	}

	btn.Children(func() {
		col := theme.TextPrimary
		if primary {
			col = theme.AccentText
		}
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case stoppable:
				// 方块停止图标：告诉用户这一下是按下去停，不是再转一圈。
				ui.Icon(iconStop).Style(s.FontSize(13), s.TextColor(col))
			case mine:
				// 跑着的时候图标转起来，兼作进度提示
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
				ui.Icon(iconSync).Style(s.FontSize(14), s.TextColor(col)).Rotate(
					btn.Loop("sync-btn-spin", theme.SpinPeriod, ui.Linear) * 360)
			default:
				ui.Icon(ico).Style(s.FontSize(14), s.TextColor(col))
			}
			ui.Text(text).Style(s.FontSize(theme.TextXS), s.FontWeight(600), s.TextColor(col))
		})
	})
}

// profileStopLabel 是剖析期间按钮上的文字。向上取整：开始显示 30s，最后
// 不足 1 秒显示 1s，不会出现已经停了却写着 0s 的那一帧。
func profileStopLabel(start, now time.Time) string {
	left := int(start.Add(profileWindow).Sub(now).Seconds())
	if left < 0 {
		left = 0
	}
	if start.Add(profileWindow).Sub(now) > time.Duration(left)*time.Second {
		left++
	}
	return fmt.Sprintf("停止剖析 · %ds", left)
}
