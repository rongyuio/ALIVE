package ui

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"alive/internal/images"
	"alive/internal/live"
)

// danmuPart 是正文的一段：一段文字，或一个表情图。
type danmuPart struct {
	text  string
	emote *live.Emote
}

// danmuEmoteScale 是表情相对字号的倍率。
//
// 各平台的原始尺寸对不上：B 站表情自带 20×20，斗鱼网页显示 28（正文 13），
// 虎牙也是 28×24。这里统一按字号放大，不直接用平台给的像素值——那是给
// 它们自己的字号配的，照搬会在一处过大、一处过小。
const danmuEmoteScale float32 = 1.35

// splitDanmuText 把正文按 [表情名] 切成文字段和表情段。
//
// 能不能换成图由两处决定：本条弹幕自带的 Emotes（B 站协议下发），以及
// 平台基础表情表（斗鱼等）。两处都没有的方括号原样留着——用户打一个
// [备注] 不该从屏幕上消失。
func splitDanmuText(platform live.Platform, text string, emotes []live.Emote) []danmuPart {
	own := make(map[string]live.Emote, len(emotes))
	// inline 是没有名字、只靠位置对应的表情（抖音富文本里的图）。
	// 正文用 live.InlineEmote 占位，按出现顺序依次取。
	var inline []live.Emote
	for _, e := range emotes {
		if e.URL == "" {
			continue
		}
		if e.Name == "" {
			inline = append(inline, e)
			continue
		}
		own[e.Name] = e
	}
	lookup := func(name string) (live.Emote, bool) {
		if e, ok := own[name]; ok {
			return e, true
		}
		return live.PlatformEmote(platform, name)
	}

	runes := []rune(text)
	var parts []danmuPart
	var plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			parts = append(parts, danmuPart{text: plain.String()})
			plain.Reset()
		}
	}

	for i := 0; i < len(runes); {
		if runes[i] == live.InlineEmote && len(inline) > 0 {
			flush()
			emote := inline[0]
			inline = inline[1:]
			parts = append(parts, danmuPart{emote: &emote})
			i++
			continue
		}
		if runes[i] == '[' {
			if j := indexRune(runes, ']', i+1); j > i+1 {
				name := string(runes[i : j+1])
				if e, ok := lookup(name); ok {
					flush()
					emote := e
					parts = append(parts, danmuPart{emote: &emote})
					i = j + 1
					continue
				}
			}
		}
		plain.WriteRune(runes[i])
		i++
	}
	flush()
	return parts
}

func indexRune(runes []rune, r rune, from int) int {
	for i := from; i < len(runes); i++ {
		if runes[i] == r {
			return i
		}
	}
	return -1
}

// danmuEmoteSize 算表情在当前字号下的显示宽高，保持原比例。
//
// 平台给的宽高偶尔缺失（抖音的表情表只有 URL），按 1:1 兜底。
func danmuEmoteSize(e live.Emote, fontSize float32) (float32, float32) {
	h := fontSize * danmuEmoteScale
	if e.Width <= 0 || e.Height <= 0 {
		return h, h
	}
	return h * float32(e.Width) / float32(e.Height), h
}

// danmuSpans 是带表情的正文：文本按表情占位符切开后的 spans，
// 以及每个内联对象位置对应的表情。
type danmuSpans struct {
	spans []ui.Span
	// objs 是内联对象位置 → 表情与它的显示宽度（DIP）。宽度在建 span
	// 时就算出来了，构建期取图要用它，绘制回调里就不用再算。
	objs map[int]danmuObject
	// hasEmote 报告这条正文里有没有可渲染的表情。没有时调用方走纯文本，
	// 不为了一个 U+FFFC 走富文本。
	hasEmote bool
}

// danmuObject 是一个内联表情对象：表情本身与它的显示宽度。
type danmuObject struct {
	emote live.Emote
	w     float32
}

// buildDanmuSpans 把一条弹幕的正文变成 spans。
func buildDanmuSpans(platform live.Platform, text string, emotes []live.Emote, fontSize float32) danmuSpans {
	parts := splitDanmuText(platform, text, emotes)
	out := danmuSpans{objs: map[int]danmuObject{}, spans: make([]ui.Span, 0, len(parts))}
	pos := 0
	for _, p := range parts {
		if p.emote == nil {
			out.spans = append(out.spans, ui.Span{Text: p.text, Style: style.FontSize(fontSize)})
			pos += len([]rune(p.text))
			continue
		}
		w, h := danmuEmoteSize(*p.emote, fontSize)
		out.spans = append(out.spans, ui.Span{
			Text: "￼",

			// 表情不坐在基线上：留一点下沉，和汉字的重心对齐。
			ObjectWidth:   w,
			ObjectHeight:  h * 0.78,
			ObjectDescent: h * 0.22, Style: style.FontSize(fontSize),
		})
		out.objs[pos] = danmuObject{emote: *p.emote, w: w}
		out.hasEmote = true
		pos++
	}
	return out
}

// setWeight 把每条 span 的字重钉成 w。
//
// spans 是入队时切好、飞屏层每帧只读的那一份，就地改：量宽读的是 span 自己
// 的字重，和画上去的那个不一致时量出来偏窄，尾巴会提前离开画面。
func (s danmuSpans) setWeight(w int) {
	for i := range s.spans {
		s.spans[i].Style = style.Of(s.spans[i].Style, style.FontWeight(style.Weight(w)))
	}
}

// richText 按参数构建富文本，并把表情图挂到内联对象上。
//
// 取图在构建期完成，绘制回调里只画：回调可能被反复调用（纯重绘帧会复用它），
// 在里面取图会变成每帧一次缓存查询，甚至触发加载。
func (s danmuSpans) richText(fontSize float32, color func() style.Color) ui.Element {
	// 1.0 里内联对象就是元素本身：把它摆到字中间，RichText 按行排版。
	// 取图仍在构建期完成，绘制时只画。
	el := ui.RichText(func() {
		at := 0
		for _, sp := range s.spans {
			if sp.ObjectWidth > 0 {
				if ob, ok := s.objs[at]; ok {
					if src := images.Image(ob.emote.URL, ob.w); src != nil {
						ui.Image(images.At(src)).Fit(ui.Contain).
							Style(style.Width(sp.ObjectWidth), style.Height(sp.ObjectHeight))
					}
				}
				at++
				continue
			}
			ui.Text(sp.Text).Style(style.FontSize(fontSize))
			at += len([]rune(sp.Text))
		}
	})
	return el.Style(style.FontSize(fontSize), style.TextColor(color))
}
