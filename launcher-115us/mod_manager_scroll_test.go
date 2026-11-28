package main

import "testing"

func TestModListScrollBoundsAndInput(t *testing.T) {
	v := &modManagerView{items: offlineModListItems(12)}
	v.setScroll(-100)
	if v.scrollOffset() != 0 {
		t.Fatal("滚动不得小于零")
	}
	v.setScroll(99999)
	if v.scrollOffset() != v.maxScroll() {
		t.Fatal("滚动不得超过内容末端")
	}
	v.items = offlineModListItems(1)
	if v.scrollOffset() != 0 {
		t.Fatal("列表数量缩小时偏移必须夹紧")
	}
	v.items = offlineModListItems(12)
	v.setScroll(0)
	for _, scale := range []float32{1, 1.5} {
		a := &app{mods: v, dpi: scale, regions: layoutRegions{hasMods: true, modsViewport: rect{64 * scale, 160 * scale, 832 * scale, modListHeight * scale}, modsScrollTrack: rect{882 * scale, 160 * scale, 14 * scale, modListHeight * scale}, modsScrollThumb: rect{882 * scale, 160 * scale, 14 * scale, 28 * scale}}}
		v.setScroll(0)
		a.modManagerWheel(-120, 100*scale, 180*scale)
		if v.scrollOffset() != 48 {
			t.Fatal("滚轮应按逻辑像素滚动，与DPI无关")
		}
		a.modManagerWheel(120000, 100*scale, 180*scale)
		if v.scrollOffset() != 0 {
			t.Fatal("滚轮上边界失败")
		}
		a.modManagerWheel(-120000, 100*scale, 180*scale)
		if v.scrollOffset() != v.maxScroll() {
			t.Fatal("滚轮下边界失败")
		}
		before := v.scrollOffset()
		a.modManagerWheel(120, 20*scale, 20*scale)
		if v.scrollOffset() != before {
			t.Fatal("列表外滚轮不应修改偏移")
		}
		v.setScroll(0)
		if !a.modScrollPointerDown(889*scale, 320*scale) || v.scrollOffset() != modListHeight {
			t.Fatal("轨道点击应向下翻页")
		}
		v.setScroll(400)
		a.regions.modsScrollThumb.y = 230 * scale
		a.modScrollPointerDown(889*scale, 170*scale)
		if v.scrollOffset() != 400-modListHeight {
			t.Fatal("轨道点击应向上翻页")
		}
		a.modScrollPointerDown(889*scale, 235*scale)
		if !a.modScrollDragging {
			t.Fatal("点击滑块应进入拖动")
		}
		a.modScrollPointerMove(9999 * scale)
		if v.scrollOffset() != v.maxScroll() {
			t.Fatal("拖动下边界失败")
		}
		a.modScrollPointerMove(-9999 * scale)
		if v.scrollOffset() != 0 {
			t.Fatal("拖动上边界失败")
		}
		if !a.modScrollPointerUp() || a.modScrollDragging {
			t.Fatal("松开应结束拖动")
		}
		v.items = offlineModListItems(2)
		a.modManagerWheel(-120, 100*scale, 180*scale)
		if v.scrollOffset() != 0 {
			t.Fatal("不溢出的两项不可滚动")
		}
		v.items = offlineModListItems(12)
	}
}
