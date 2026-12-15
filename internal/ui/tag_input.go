package ui

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
func danmuTagInput(tags *[]string, label, placeholder string) (ui.Element, *bool) {
	c := ui.Current()
	changed := new(bool)
	t := c.Theme()
	e := ui.Box().Style(style.MinWidth(0), style.Radius(t.Radius), style.Overflow(style.Clip))
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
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

	border := style.Palette.Border
	// TODO(mygo 1.0): IsDisabled is gone: a drawing reads p.Disabled(), true while the element or one it is inside is disabled
	if !e.IsDisabled() {
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case e.FocusWithin():
			border = style.Palette.Accent
		case e.Hovered():
			border = t.Border.Mix(t.Text, 0.25)
		}
	}
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	e.Style(style.Background(style.Palette.Surface.Alpha(0.5))).Style(style.BorderWidth(1), style.BorderColor(e.AnimateColor("border", border, ui.Animation{Duration: 160 * time.Millisecond})))
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	e.Transition(ui.ElementTransition{Animation: &ui.Smooth, Size: true})

	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	_, line := c.MeasureText(0, ui.Span{Text: "Ag"})
	height, inset := line+t.Space(1.5), t.Space(.75)
	var input ui.Element
	e.Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(inset) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Wrap(true), style.Align(style.Center), style.AlignContent(style.Start), style.Gap(t.Space(1.5)), style.Padding(inset), style.Cursor(style.CursorText))
		var removed string
		row.Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, tag := range *tags {
				// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .PaddingStart(t.Space(2.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .PaddingEnd(t.Space(.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingEnd(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(height / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(t.Background.Mix(t.Text, .05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				chip := ui.Row().Key(tag).Style(style.Height(height), style.MinWidth(0), style.MaxWidth(style.Percent(100)), style.NoShrink(true), style.Align(style.Center), style.Gap(t.Space(.5)), style.PaddingStart(t.Space(2.25)), style.PaddingEnd(t.Space(.75)), style.Radius(height/2), style.Background(t.Background.Mix(t.Text, .05)), style.BorderWidth(1), style.BorderColor(style.Palette.
					Border), style.Cursor(style.CursorDefault)).KeepFocus()
				chip.Children(func() {
					ui.Text(tag).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).Unselectable()
					size := t.Space(4)
					// TODO(mygo 1.0): .Size(size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(size / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					del := ui.ButtonBase().Label("移除"+tag).Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size/2), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).KeepFocus()
					color := style.Palette.TextMuted
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if !del.IsDisabled() && (del.Hovered() || del.FocusVisible()) {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						del.Style(style.Background(style.Palette.Surface))
						color = style.Palette.Text
					}
					del.Children(func() {
						// TODO(mygo 1.0): .Size(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(iconX).Style(style.Width(t.Space(3)), style.Height(t.Space(3)), style.TextColor(color))
					})
					// TODO(mygo 1.0): this handler changes removed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					del.OnClick(func() {
						removed = tag
					})
				})
			}
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.draft in a *ui.Signal and pass it
			// TODO(mygo 1.0): .Basis(t.Space(25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Basis(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .MinWidth(t.Space(20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(t.Space(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			input = ui.TextInputBase(&st.draft).
				OnTextKey(func(k ui.TextKey) bool {
					if k.Key != ui.KeyEnter || k.Mods != 0 {
						return false
					}
					if add(st.draft) {
						st.draft = ""
						// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
						c.Invalidate()
					}
					return true
				}).Style(style.Grow(1), style.Basis(t.Space(25)), style.MinWidth(t.Space(20)), style.Height(height), style.Padding(0, t.Space(1.25))).
				FocusRing(false)

			input.Label(label)
			if len(*tags) == 0 && placeholder != "" {
				input.Placeholder(placeholder)
			}
		})
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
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
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if row.Clicked() && !focused {
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			input.Focus()
		}
		if *changed {
			c.Invalidate()
		}
	})
	return e, changed
}
