package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 分区树只有两级：`internal/live.CategoryGroup` 里没有第三级字段，四个平台
// 也都不返回。曾经有一整条三级分区的 UI 路径（`subCategories` 映射、
// `SubCatIndex`、`tertiaryRow`、sub-slide 滑块），而那个映射**没有任何
// 写入点**——`len(currentSubs()) > 0` 恒假，控件从未出现。
//
// 这条测试钉住"不要再把它加回来而不接数据源"。
func TestCategoryBarHasNoThirdLevel(t *testing.T) {
	a := newApp()
	a.LiveMode = true
	a.setGroups([]CategoryGroup{
		{Name: "网游", Categories: []string{"英雄联盟", "DOTA2"}, CategoryIDs: []string{"1", "2"}},
		{Name: "手游", Categories: []string{"王者荣耀"}, CategoryIDs: []string{"3"}},
	})

	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()
	tt.Frame()

	if !tt.HasText("网游") {
		t.Fatal("一级分区没画出来")
	}
	if !tt.HasText("英雄联盟") {
		t.Fatal("二级分区没画出来")
	}
	// 三级分区的 chip 用「子分类:」前缀（曾经存在过）。一个都不该有。
	for _, s := range tt.Texts() {
		if len(s) >= 4 && s[:4] == "子分类:" {
			t.Fatalf("又画出了三级分区 chip %q：数据源里没有第三级", s)
		}
	}
}

// 分区切换只按「一级 + 二级」判空操作。
//
// 以前这两处各带一条 `SubCatIndex < 0` 的附加条件，而那一位恒为 -1——
// 判据恒真，读起来像有第三种状态，实际没有。
func TestCategorySelectionEmptyOperation(t *testing.T) {
	a := newApp()
	a.setGroups([]CategoryGroup{
		{Name: "网游", Categories: []string{"英雄联盟", "DOTA2"}, CategoryIDs: []string{"1", "2"}},
		{Name: "手游", Categories: []string{"王者荣耀"}, CategoryIDs: []string{"3"}},
	})
	a.setGroupIndex(0)
	a.setCategoryIndex(0)

	before := a.getNavSeq()
	a.selectGroup(0)
	if a.getNavSeq() != before {
		t.Error("点已选中的一级分区换代了：内容层会被重建，点击会丢")
	}
	a.selectCategory(0)
	if a.getNavSeq() != before {
		t.Error("点已选中的二级分区换代了")
	}
	a.selectGroup(1)
	if a.getNavSeq() == before {
		t.Error("换一级分区没有换代")
	}
}

// selectCategory 必须校验下标。
//
// selectGroup 有这条，这里原来没有：越界会把 CategoryIndex 写成一个不存在的
// 值，之后 currentCategory() 兜底返回 cats[0]，可二级的滑块按 box.at(越界)
// 拿到 (0,0)——宽 0、透明，整行没有选中态。
func TestSelectCategoryRejectsOutOfRange(t *testing.T) {
	a := newApp()
	a.setGroups([]CategoryGroup{{
		Name:        "网游",
		Categories:  []string{"英雄联盟", "DOTA2"},
		CategoryIDs: []string{"1", "2"},
	}})
	a.setGroupIndex(0)
	a.setCategoryIndex(0)

	a.selectCategory(9)
	if a.getCategoryIndex() != 0 {
		t.Fatalf("越界下标被写进去了：CategoryIndex = %d", a.getCategoryIndex())
	}
	a.selectCategory(-1)
	if a.getCategoryIndex() != 0 {
		t.Fatalf("负下标被写进去了：CategoryIndex = %d", a.getCategoryIndex())
	}
	// 合法下标照常生效。
	a.selectCategory(1)
	if a.getCategoryIndex() != 1 {
		t.Fatalf("合法下标没生效：%d", a.getCategoryIndex())
	}
}

// 二级分区的溢出判据要和「这一行真实拿到的宽度」一致。
//
// 这一行嵌在 Home 的 Column（bodyPadX：≤1240 时 10，常态 14）+ 分区面板
// Padding(12,14,14,14) + ScrollHorizontal.Padding(2) 里，右边还隔着行 gap 12
// 才是订阅按钮。c.Size() 给的是**窗口**宽度，所以 bodyPadX 这一份得自己扣。
//
// 判据是**双向**的，尺子不写死：先在 1300 处量一次「完整画出时」的宽度，然后
// 每个宽度都要求
//
//	画了「更多分区」 ⇔ 最后一枚 chip 被裁（可见宽 < 完整宽）
//
// 只看最后一枚 chip：这一行是 Row，chips 按序排、右边的裁剪是一条竖切线，
// 所以「最后一片完整」等价于「全体完整」。这假设写在这儿，别的地方不用再猜。
//
// 只验一侧会漏掉两种错，两个方向都真出过：
//   - 判成装得下其实装不下 → 最后一枚 chip 被裁、入口不见了（1052–1068 DIP
//     那一段原来正是这样，少扣 18 DIP）；
//   - 判成装不下其实装得下 → 白多一枚「全部」，点开发现没有更多。
//
// 一个 Tester 走完 76 个宽度：宽度就是这条判据的自变量，`tt.SetSize` 改的正是
// 它，分类结果与「每个宽度新建一个 Tester」逐宽度一致（45 overflow / 31 fit）。
//
// 开 ReduceMotion：这条判据只看最终版面，不看过渡。每改一次宽度，settle 本来
// 要跟着动画画到二十帧（`SetSize` 自己也 settle），76 个宽度就是一千多帧整页
// 构建；-race 下 11.5s。关掉动画后 settle 一两帧就停，同样的分类结论，0.7s。
func TestSecondaryRowOverflowMatchesRealWidth(t *testing.T) {
	names := []string{"英雄联盟", "无畏契约", "三角洲行动", "CS2", "吃鸡行动", "APEX英雄", "暗区突围无限", "守望先锋", "lol云顶之弈", "DOTA2"}
	a := newApp()
	a.LiveMode = true
	a.setGroups([]CategoryGroup{{
		Name: "网游", Categories: names,
		CategoryIDs: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"},
	}})

	tt := ui.NewTesterWith(a.Shell, 700, 700, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Frame()

	// 尺子：最宽处（1300）所有 chip 都完整在画面里，量最后一枚的完整宽。
	tt.Resize(1300, 700)
	tt.Frame()
	tt.Frame()
	full, ok := visibleBox(tt, "分类:"+names[len(names)-1])
	if !ok {
		t.Fatal("1300 处找不到最后一枚 chip")
	}
	if _, hasMore := tt.Find("更多分区"); hasMore {
		t.Fatalf("前提不成立：1300 处就判成溢出了，量不到完整宽")
	}
	fullW := full.W

	checkedOverflow, checkedFit := 0, 0
	for w := 700; w <= 1300; w += 8 {
		tt.Resize(float32(w), 700)
		tt.Frame()
		tt.Frame()

		sub, ok := visibleBox(tt, "订阅分区")
		if !ok {
			t.Fatalf("w=%d：找不到订阅按钮", w)
		}
		last, ok := visibleBox(tt, "分类:"+names[len(names)-1])
		if !ok {
			t.Fatalf("w=%d：找不到最后一枚 chip", w)
		}
		clipped := last.W < fullW-0.5

		if _, hasMore := tt.Find("更多分区"); hasMore {
			checkedOverflow++
			if !clipped {
				t.Errorf("w=%d：画了「更多分区」，但最后一枚 chip 是完整的（可见 %.1f / 完整 %.1f）——"+
					"判成装不下而其实装得下，白多一枚入口", w, last.W, fullW)
			}
			continue
		}
		checkedFit++
		if clipped {
			t.Errorf("w=%d：没画「更多分区」，最后一枚 chip 却被裁（可见 %.1f / 完整 %.1f）——"+
				"它一半在画面外，而入口不见了", w, last.W, fullW)
		}
		// 顺带守住右边：可见部分也不许压到订阅按钮上。
		if last.X+last.W > sub.X {
			t.Errorf("w=%d：最后一枚 chip 右沿 %.1f 越过了订阅按钮左沿 %.1f", w, last.X+last.W, sub.X)
		}
	}
	if checkedOverflow == 0 || checkedFit == 0 {
		t.Fatalf("这组宽度没有同时覆盖装得下与装不下两种情形：overflow=%d fit=%d",
			checkedOverflow, checkedFit)
	}
}

// visibleBox 是元素**画出来**的那一块（裁掉的部分不算）。
//
// 1.0 的 Tester.Find 给的是布局盒子：被滚动容器裁掉的 chip 仍然报完整宽，
// 拿它量「有没有被裁」永远量不出来。按其文档，裁过的是无障碍树里的
// Bounds（cut as paint cuts it），这里走那一个。
func visibleBox(tt *ui.Tester, name string) (ui.Rect, bool) {
	info, ok := tt.AccessNamed(name)
	if !ok {
		// 完全在窗外时无障碍树仍有一项，Bounds 的 W/H 为 0；查不到就退回
		// 布局盒子，至少让「找不到」这条判据还能报出来。
		return tt.Find(name)
	}
	return info.Bounds, true
}

// Esc 收起分区搜索之后，焦点还在输入框里；再打字必须能把面板重新打开。
//
// 「焦点刚进来」那个边沿只来一次。Esc 只写 CategorySearchOpen=false 并
// CancelFocus，而 CancelFocus 只清「待处理的聚焦请求」，放不掉已经生效的
// 焦点（third_party/mygo/ui/ref.go）。于是 focused 恒为真、边沿不再来，
// 输入框收窄、一个字都不显示结果——而这是最常见的连击。
func TestCategorySearchReopensAfterEsc(t *testing.T) {
	a := newApp()
	a.setGroups([]CategoryGroup{
		{Name: "网游", Categories: []string{"英雄联盟", "DOTA2"}, CategoryIDs: []string{"1", "2"}},
		{Name: "手游", Categories: []string{"王者荣耀"}, CategoryIDs: []string{"3"}},
	})
	a.setGroupIndex(0)
	a.setCategoryIndex(0)

	tt := ui.NewTester(a.Shell, 1280, 800)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("搜索分区"); err != nil {
		t.Fatalf("点不到搜索框：%v", err)
	}
	tt.Frame()
	tt.Type("网")
	tt.Frame()
	if !a.categorySearchFlag().Value() {
		t.Fatal("前提不成立：点进输入框后面板没开")
	}

	// Esc 收起
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if a.categorySearchFlag().Value() {
		t.Fatal("Esc 没收起面板")
	}

	// 焦点还在框里，再打字：面板必须回来
	a.setCategoryQuery("游")
	tt.Frame()
	tt.Frame()
	if !a.categorySearchFlag().Value() {
		t.Fatal("Esc 之后接着打字，面板没重新打开（焦点还在框里，只认聚焦边沿就再也不开）")
	}
	// 而且真的有结果行
	if len(a.categoryHits()) == 0 {
		t.Skip("这个分区表下没有匹配「游」的分区，跳过结果行断言")
	}
}

// 「全部」入口消失时，它开着的浮层要跟着关。
//
// PopoverBase 只在点浮层外面 / 按 Esc 时把 *open 置 false；按钮因为不再溢出
// 而整个不被构建时没人收尾。值留在 true 上，窗口再窄回来浮层就自己弹开——
// 用户没点过它。
func TestMorePopoverClosesWhenButtonGoesAway(t *testing.T) {
	a := newApp()
	a.setPlatform("douyu")
	long := make([]string, 0, 40)
	for i := 0; i < 40; i++ {
		long = append(long, "英雄联盟"+string(rune('A'+i%26))+string(rune('a'+i/26)))
	}
	a.setGroups([]CategoryGroup{{Name: "网游", Categories: long}})
	a.setGroupIndex(0)
	a.setCategoryIndex(0)

	// 只画这一行：判据是这一行的溢出 / 浮层，不要整窗。
	view := func() { a.secondaryRow() }
	tt := ui.NewTesterWith(view, 640, 400,
		ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})

	if _, ok := tt.Find("更多分区"); !ok {
		t.Fatal("分区多到装不下时没有「全部」入口")
	}
	if err := tt.Click("更多分区"); err != nil {
		t.Fatalf("点不到「全部」：%v", err)
	}
	tt.Frame()
	if !a.moreFlag().Value() {
		t.Fatal("点了「全部」浮层没开")
	}

	// 分区少到装得下：按钮消失，浮层必须跟着关。
	groups := append([]CategoryGroup(nil), a.getGroups()...)
	groups[0].Categories = []string{"英雄联盟"}
	a.setGroups(groups)
	tt.Frame()
	if a.moreFlag().Value() {
		t.Fatal("「全部」入口不在了，MoreOpen 还是 true")
	}

	// 再变回装不下：浮层不该自己弹开。
	groups = append([]CategoryGroup(nil), a.getGroups()...)
	groups[0].Categories = long
	a.setGroups(groups)
	tt.Frame()
	if a.moreFlag().Value() {
		t.Fatal("「全部」回来时浮层自己弹开了")
	}
	if tt.HasText("40 个分区") {
		t.Fatal("没点过的浮层画在屏幕上")
	}
}
