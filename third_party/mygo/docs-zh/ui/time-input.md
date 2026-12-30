# 时间输入

<!-- preview time-input 120 -->

`ui.TimeInput` 返回一个时间输入框，显示 `*Signal[time.Time]` 的时刻，采用用户区域格式（`Context.Region`）的小时制：15:04 或 3:04 PM。小时、分钟和上下午各自可获得键盘焦点，如同 AppKit 日期选择器的分段：Up 和 Down 循环步进获得焦点的分段，并跳过时钟拨快时略过的时刻；键入数字设置它，小时输入完后转到分钟；键入 AM 或 PM 的首字母（或当前语言中对应名称的首字母）选择上下午；Left 和 Right 在分段之间移动。上下午的名称和位置取决于窗口的语言：中文为“下午3:04”，上下午在前。设置时间会保留值的日期和时区。

```go
alarm := ui.NewSignal(time.Date(2026, 10, 15, 7, 30, 0, 0, time.Local))
ui.TimeInput(alarm).Label("Alarm")
```

单击小时或分钟会让它获得焦点。在触摸屏上，轻点它们会显示屏幕键盘的数字键用于输入，轻点上下午则切换上下午，与 UIKit 的紧凑日期选择器一样。在[字段](form.md)中，字段的标签为整个输入框命名。与[日期输入](date-input.md)一起使用时，两者编辑同一个 `time.Time`。

`ui.TimeInput` 返回 `*ui.TimeInputElement`（内嵌代表该组的 `ui.Element`）：`Style` 用于设置整个输入框及其 `style.FocusWithin` 边框，`SegmentStyle` 用于设置小时、分钟和上下午分段的样式（包括 `style.Focused`，传入空的 `style.Focused()` 可清除默认的强调色填充），`SeparatorStyle` 用于设置小时与分钟之间分隔符的样式，`Focus` 和 `AutoFocus` 将焦点移到第一个分段：

```go
ui.TimeInput(alarm).Label("Alarm").
	Style(s.Padding(4, 8), s.FocusWithin(s.BorderColor(s.Palette.BorderStrong))).
	SegmentStyle(
		s.Padding(2, 4),
		s.Focused(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
	).
	SeparatorStyle(s.TextColor(s.Palette.TextMuted))
```

## 辅助功能

辅助技术看到几个微调按钮，名称由输入框的标签和窗口语言中的“小时”“分钟”“上下午”组成，可像 Up 和 Down 那样步进。
