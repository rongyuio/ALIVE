package ui

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type tagInputState struct {
	draft   string
	focused bool
}

// danmuTagInput 是屏蔽词编辑器：已加的标签是胶囊，后面跟一个输入框。
// 返回元素和本帧的变更标记。
//
// 回车、逗号或失焦提交草稿；点胶囊上的叉删除；重复（忽略大小写）不再添加。
func danmuTagInput(c *ui.Context, tags *[]string, label, placeholder string) (ui.Element, *bool) {
	changed := new(bool)
	t := c.Theme()
	e := ui.Box(c).MinWidth(0).Radius(t.Radius).Clip()
	st := *ui.Local(e, "danmu-tag-input", func() *tagInputState { return &tagInputState{} })

	add := func(text string) bool {
		tag := strings.TrimSpace(text)
		if tag == "" {
			return true
		}
		if slices.IndexFunc(*tags, func(s string) bool { return strings.EqualFold(s, tag) }) >= 0 {
			return false
		}
		*tags = append(slices.Clip(*tags), tag)
		*changed = true
		return true
	}
	remove := func(tag string) {
		if i := slices.Index(*tags, tag); i >= 0 {
			*tags = slices.Concat((*tags)[:i], (*tags)[i+1:])
			*changed = true
		}
	}

	border := t.Border
	if !e.IsDisabled() {
		switch {
		case e.FocusWithin():
			border = t.Accent
		case e.Hovered():
			border = t.Border.Mix(t.Text, 0.25)
		}
	}
	e.Background(t.Surface.Alpha(0.5)).
		Border(1, e.AnimateColor("border", border, ui.Animation{Duration: 160 * time.Millisecond}))
	e.Transition(ui.ElementTransition{Animation: &ui.Smooth, Size: true})

	_, line := c.MeasureText(0, ui.Span{Text: "Ag"})
	height, inset := line+t.Space(1.5), t.Space(.75)
	var input ui.Element
	e.Children(func() {
		row := ui.Row(c).FillWidth().Shrink(0).Wrap().AlignItems(ui.Center).
			AlignContent(ui.Start).Gap(t.Space(1.5)).Padding(inset).Cursor(ui.CursorText)
		var removed string
		row.Children(func() {
			for _, tag := range *tags {
				chip := ui.Row(c.Key(tag)).Height(height).MinWidth(0).MaxWidthPercent(100).Shrink(0).
					AlignItems(ui.Center).Gap(t.Space(.5)).
					PaddingStart(t.Space(2.25)).PaddingEnd(t.Space(.75)).
					Radius(height/2).Background(t.Background.Mix(t.Text, .05)).
					Border(1, t.Border).Cursor(ui.CursorDefault).KeepFocus()
				chip.Children(func() {
					ui.Text(c, tag).SingleLine().Ellipsis("…").MinWidth(0).Unselectable()
					size := t.Space(4)
					del := ui.ButtonBase(c).Label("移除"+tag).Size(size, size).Shrink(0).
						Radius(size / 2).Center().KeepFocus().Cursor(ui.CursorPointer)
					color := t.TextMuted
					if !del.IsDisabled() && (del.Hovered() || del.FocusVisible()) {
						del.Background(t.Surface)
						color = t.Text
					}
					del.Children(func() {
						ui.Icon(c, iconX).Size(t.Space(3), t.Space(3)).TextColor(color)
					})
					if del.Clicked() {
						removed = tag
					}
				})
			}
			input = ui.TextInputBase(c, &st.draft).Grow(1).Basis(t.Space(25)).
				MinWidth(t.Space(20)).Height(height).Padding(0, t.Space(1.25)).
				FocusRing(false).OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || k.Mods != 0 {
					return false
				}
				if add(st.draft) {
					st.draft = ""
					c.Invalidate()
				}
				return true
			})
			input.Label(label)
			if len(*tags) == 0 && placeholder != "" {
				input.Placeholder(placeholder)
			}
		})
		if input.Changed() && strings.Contains(st.draft, ",") {
			parts := strings.Split(st.draft, ",")
			for _, part := range parts[:len(parts)-1] {
				add(part)
			}
			st.draft = parts[len(parts)-1]
		}
		focused := input.Focused()
		if st.focused && !focused {
			if add(st.draft) {
				st.draft = ""
			}
		}
		st.focused = focused
		if removed != "" {
			remove(removed)
		}
		if row.Clicked() && !focused {
			input.Focus()
		}
		if *changed {
			c.Invalidate()
		}
	})
	return e, changed
}
