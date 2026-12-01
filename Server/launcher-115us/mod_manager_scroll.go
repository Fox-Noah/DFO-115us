package main

const (
	modListRowHeight = float32(88)
	modListRowStep   = float32(100)
	modListHeight    = float32(188)
	hvModsRowBase    = hoverKind(1000)
)

type modListItem struct {
	title, purpose, order string
	action                hoverKind
}

func approvedModItems() []modListItem {
	return []modListItem{
		{"客户端插件框架", "为客户端扩展功能提供运行支持，本身不改变游戏玩法。", "加载顺序 1", hvModsHost},
		{"中文输入支持", "支持在游戏中输入中文，启用时自动关联客户端插件框架。", "加载顺序 2 · 依赖框架", hvModsChinese},
	}
}

func (v *modManagerView) listItems() []modListItem {
	if v.items != nil {
		return v.items
	}
	return approvedModItems()
}

func (v *modManagerView) maxScroll() float32 {
	n := len(v.listItems())
	if n == 0 {
		return 0
	}
	return max(float32(n)*modListRowStep-(modListRowStep-modListRowHeight)-modListHeight, 0)
}

func (v *modManagerView) scrollOffset() float32 {
	return min(max(v.scroll, 0), v.maxScroll())
}

func (v *modManagerView) setScroll(value float32) {
	v.scroll = min(max(value, 0), v.maxScroll())
}

type modRowRegion struct {
	region rect
	index  int
}

func intersectRect(a, b rect) rect {
	x, y := max(a.x, b.x), max(a.y, b.y)
	r, bottom := min(a.x+a.w, b.x+b.w), min(a.y+a.h, b.y+b.h)
	return rect{x, y, max(r-x, 0), max(bottom-y, 0)}
}

// Wheel, track and thumb all update one logical offset. They never resize the
// page or change the active plugin allowlist.
func (a *app) modManagerWheel(delta float32, x, y float32) {
	lr := a.regions
	if !lr.hasMods || lr.hasOverlay || (!lr.modsViewport.hit(x, y) && !lr.modsScrollTrack.hit(x, y)) {
		return
	}
	a.mu.Lock()
	if a.mods != nil {
		a.mods.setScroll(a.mods.scrollOffset() - delta/120*48)
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) modScrollPointerDown(x, y float32) bool {
	lr := a.regions
	if !lr.hasMods || lr.hasOverlay || !lr.modsScrollTrack.hit(x, y) {
		return false
	}
	a.mu.Lock()
	if a.mods != nil && a.mods.maxScroll() > 0 {
		if lr.modsScrollThumb.hit(x, y) {
			a.modScrollDragging = true
			a.modScrollGrab = y - lr.modsScrollThumb.y
		} else {
			step := modListHeight
			if y < lr.modsScrollThumb.y {
				step = -step
			}
			a.mods.setScroll(a.mods.scrollOffset() + step)
		}
	}
	a.mu.Unlock()
	a.invalidateView()
	return true
}

func (a *app) modScrollPointerMove(y float32) bool {
	if !a.modScrollDragging {
		return false
	}
	lr := a.regions
	travel := lr.modsScrollTrack.h - lr.modsScrollThumb.h
	a.mu.Lock()
	if a.mods != nil && travel > 0 {
		a.mods.setScroll((y - a.modScrollGrab - lr.modsScrollTrack.y) / travel * a.mods.maxScroll())
	}
	a.mu.Unlock()
	a.invalidateView()
	return true
}

func (a *app) modScrollPointerUp() bool {
	wasDragging := a.modScrollDragging
	a.modScrollDragging = false
	return wasDragging
}
