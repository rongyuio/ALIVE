package ui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/theme"
)

// danmuTagInput 是屏蔽词编辑器：已加的标签是胶囊，后面跟一个输入框。
//
// 回车、逗号或失焦提交草稿；点胶囊上的叉删除；重复（忽略大小写）不再添加。
// onChange 在词表真的变了之后跑一次，调用方拿它标脏落盘。
//
// 1.0 的视图只建一次：标签列表、草稿、焦点都活在信号里，胶囊用 ui.For 跟，
// 而不是构建期 for 一遍。tags 仍是应用那份切片（落盘与诊断都读它），这里
// list 就是状态的唯一来源（App 的 danmuFiltersSig），这里不再另拷一份。
func danmuTagInput(list *ui.Signal[[]string], label, placeholder string, onChange func()) ui.Element {
	c := ui.Current()
	// 读一次：胶囊尺寸按当前窗口主题的度量算。
	t := ui.Untrack(c.Theme)

	draft := ui.NewSignal("")

	// 外框的底色、描边和焦点/悬停的强调都在这里：聚焦（FocusWithin）变强调色，
	// 悬停把边框提亮一档，各走 160ms 颜色过渡。
	e := ui.Box().Style(style.MinWidth(0), style.Radius(t.Radius), style.Overflow(style.Clip),
		style.Background(theme.MediaRow),
		style.BorderWidth(1), style.BorderColor(theme.MediaRowLine),
		style.Dynamic(func() style.Attr {
			return style.Of(
				style.FocusWithin(style.BorderColor(colorNow(theme.Accent))),
				style.Hover(style.BorderColor(colorNow(theme.MediaRowLine).Mix(colorNow(theme.MediaText), .25))),
			)
		}),
		// 颜色走 Micro，换行引起的高度变化也挂在这条上（同槽只能有一份过渡）。
		ui.Animate(&ui.Transition{Animation: theme.Micro(), Colors: true, Size: true}))

	// 行高按控件主题字号量（升级前 MeasureText 用的就是这个默认字号），
	// 不是 TextSM：输入框本身继承的也是主题字号，按小一档量会把整行压矮。
	line := ui.ShapeText("Ag", style.Of(style.FontSize(t.FontSize)), 0).Height
	height, inset := line+t.Space(1.5), t.Space(.75)

	commit := func(text string) bool {
		tag := strings.TrimSpace(text)
		if tag == "" {
			return false
		}
		for _, have := range list.Peek() {
			if strings.EqualFold(have, tag) {
				return false
			}
		}
		next := append(slices.Clone(list.Peek()), tag)
		list.Set(next)
		onChange()
		return true
	}

	e.Children(func() {
		row := ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Wrap(true),
			style.Align(style.Center), style.AlignContent(style.Start),
			style.Gap(t.Space(1.5)), style.Padding(inset), style.Cursor(style.CursorText))
		var input *ui.TextInputElement
		row.OnClick(func() {
			if input != nil {
				input.Focus()
			}
		})
		row.Children(func() {
			ui.For(list, func(tag string) string { return strings.ToLower(tag) }, func(tag string) {
				chip := ui.Row().Style(style.Height(height), style.MinWidth(0), style.MaxWidth(style.Percent(100)),
					style.NoShrink(true), style.Align(style.Center), style.Gap(t.Space(.5)),
					style.PaddingStart(t.Space(2.25)), style.PaddingEnd(t.Space(.75)),
					style.Radius(height/2), style.Background(func() style.Color {
						return colorNow(theme.BgPrimary).Mix(colorNow(theme.TextPrimary), .05)
					}),
					style.BorderWidth(1), style.BorderColor(style.Palette.Border),
					style.Cursor(style.CursorDefault)).KeepFocus()
				chip.Children(func() {
					ui.Text(tag).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).Unselectable()
					size := t.Space(4)
					ui.ButtonBase().Label("移除"+tag).
						Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size/2),
							style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
							style.Background(style.Transparent), style.TextColor(style.Palette.TextMuted),
							style.Hover(style.Background(style.Palette.Surface), style.TextColor(style.Palette.Text)),
							style.FocusVisible(style.Background(style.Palette.Surface), style.TextColor(style.Palette.Text))).
						KeepFocus().
						OnClick(func() {
							cur := list.Peek()
							if i := slices.Index(cur, tag); i >= 0 {
								next := slices.Concat(cur[:i], cur[i+1:])
								list.Set(next)
								onChange()
							}
						}).
						Children(func() {
							ui.Icon(iconX).Style(style.Width(t.Space(3)), style.Height(t.Space(3)))
						})
				})
			})

			// 逗号是分隔符：出现就说明上一段已经写完。OnChange 在值变了之后跑，
			// 跟用户键入同一个时机。
			input = ui.TextInputBase(draft)
			input.OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || k.Mods != 0 {
					return false
				}
				if commit(draft.Peek()) {
					draft.Set("")
				}
				return true
			})
			input.OnChange(func() {
				text := draft.Peek()
				if !strings.Contains(text, ",") {
					return
				}
				parts := strings.Split(text, ",")
				for _, part := range parts[:len(parts)-1] {
					commit(part)
				}
				draft.Set(parts[len(parts)-1])
			})
			input.Style(style.Grow(1), style.Basis(t.Space(25)), style.MinWidth(t.Space(20)),
				style.Height(height), style.Padding(0, t.Space(1.25)))
			input.FocusRing(false)
			input.Label(label)
			if placeholder != "" {
				// 有标签时不显示占位提示（和升级前一致）。
				input.Placeholder(func() string {
					if len(list.Get()) == 0 {
						return placeholder
					}
					return ""
				})
			}

			// 失焦即提交：边沿由引擎给，不再每帧比 focused。
			input.OnFocusLeave(func() {
				if commit(draft.Peek()) {
					draft.Set("")
				}
			})
		})
	})
	return e
}
