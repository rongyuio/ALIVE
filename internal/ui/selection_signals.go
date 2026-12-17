package ui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// 选择 / 顺序状态的信号访问器。
//
// 顶栏 tab、一二级分区、关注页分区与平台筛选、订阅 chip、同步页签、分区
// 搜索高亮项、平台顺序与关注分区顺序、待切换平台，全部只有这一份信号。
// 视图读 get* 订阅，事件处理器和后台回包走 set*；这里没有普通字段副本。

func (a *App) groupIdxSig() *ui.Signal[int] {
	if a.groupIdx == nil {
		a.groupIdx = ui.NewSignal(0)
	}
	return a.groupIdx
}

func (a *App) getGroupIndex() int { return a.groupIdxSig().Get() }

func (a *App) setGroupIndex(v int) { a.groupIdxSig().Set(v) }

func (a *App) catIdxSig() *ui.Signal[int] {
	if a.catIdx == nil {
		a.catIdx = ui.NewSignal(0)
	}
	return a.catIdx
}

func (a *App) getCategoryIndex() int { return a.catIdxSig().Get() }

func (a *App) setCategoryIndex(v int) { a.catIdxSig().Set(v) }

func (a *App) followsSectionSig() *ui.Signal[int] {
	if a.followsSec == nil {
		a.followsSec = ui.NewSignal(0)
	}
	return a.followsSec
}

func (a *App) getFollowsSection() int { return a.followsSectionSig().Get() }

func (a *App) setFollowsSection(v int) { a.followsSectionSig().Set(v) }

func (a *App) followsPlatformSig() *ui.Signal[string] {
	if a.followsPlat == nil {
		a.followsPlat = ui.NewSignal("")
	}
	return a.followsPlat
}

func (a *App) getFollowsPlatform() string { return a.followsPlatformSig().Get() }

func (a *App) setFollowsPlatform(v string) { a.followsPlatformSig().Set(v) }

func (a *App) subIdxSig() *ui.Signal[int] {
	if a.subIdx == nil {
		a.subIdx = ui.NewSignal(0)
	}
	return a.subIdx
}

func (a *App) getSubIndex() int { return a.subIdxSig().Get() }

func (a *App) setSubIndex(v int) { a.subIdxSig().Set(v) }

func (a *App) syncTabSig() *ui.Signal[string] {
	if a.syncTabS == nil {
		a.syncTabS = ui.NewSignal("")
	}
	return a.syncTabS
}

func (a *App) getSyncTab() string { return a.syncTabSig().Get() }

func (a *App) setSyncTab(v string) { a.syncTabSig().Set(v) }

func (a *App) catHitSig() *ui.Signal[int] {
	if a.catHit == nil {
		a.catHit = ui.NewSignal(0)
	}
	return a.catHit
}

func (a *App) getCategoryHit() int { return a.catHitSig().Get() }

func (a *App) setCategoryHit(v int) { a.catHitSig().Set(v) }

func (a *App) platOrderSig() *ui.Signal[[]string] {
	if a.platOrder == nil {
		a.platOrder = ui.NewSignalFunc(normalizePlatformOrder(nil), slices.Equal)
	}
	return a.platOrder
}

func (a *App) getPlatformOrder() []string { return a.platOrderSig().Get() }

// platformOrderKey 是 DynamicOn 用的可比键：切片本身不能当键。
func (a *App) platformOrderKey() string { return strings.Join(a.getPlatformOrder(), "|") }

func (a *App) setPlatformOrder(v []string) {
	v = append([]string(nil), v...)
	if !slices.Equal(a.platOrderSig().Peek(), v) {
		a.platOrderSig().Set(v)
	}
}

func (a *App) secOrderSig() *ui.Signal[[]string] {
	if a.secOrder == nil {
		a.secOrder = ui.NewSignalFunc(normalizeFollowsSectionOrder(nil), slices.Equal)
	}
	return a.secOrder
}

func (a *App) getFollowsSectionOrder() []string { return a.secOrderSig().Get() }

func (a *App) sectionOrderKey() string {
	return strings.Join(a.getFollowsSectionOrder(), "|")
}

func (a *App) setFollowsSectionOrder(v []string) {
	v = append([]string(nil), v...)
	if !slices.Equal(a.secOrderSig().Peek(), v) {
		a.secOrderSig().Set(v)
	}
}

func (a *App) pendingSwitchSig() *ui.Signal[string] {
	if a.pendingSw == nil {
		a.pendingSw = ui.NewSignal("")
	}
	return a.pendingSw
}

func (a *App) getPendingSwitch() string { return a.pendingSwitchSig().Get() }

func (a *App) setPendingSwitch(v string) { a.pendingSwitchSig().Set(v) }
