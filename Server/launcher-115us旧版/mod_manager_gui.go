package main

// The real window and the offline renderer share this page and its hit regions.
func (pt painter) modManagerPanel(st *uiState, lr *layoutRegions) {
	v := st.mods
	panel := pt.rectL(36, 64, 888, 442)
	pt.fillRound(panel, pt.s(16), colPanelBg)
	pt.strokeRoundOver(panel, pt.s(16), pt.s(1), white(0x25), colPanelBg)
	pt.text("模组管理", pt.rectL(64, 83, 600, 32), 23, fontStyleBold, white(0xF5), stringAlignNear, stringAlignCenter)
	pt.text("选择下次启动要加载的功能", pt.rectL(64, 121, 720, 25), 13, fontStyleRegular, colPanelText, stringAlignNear, stringAlignCenter)
	lr.modsBack = pt.rectL(786, 88, 110, 36)
	pt.overlayButton(lr.modsBack, overlayButton{label: "返回"}, st.hover == hvModsBack, st.pressed == hvModsBack)

	lr.modsViewport = pt.rectL(64, 160, 832, modListHeight)
	rowWidth := float32(832)
	if v.maxScroll() > 0 {
		rowWidth = 808
		lr.modsScrollTrack = pt.rectL(882, 160, 14, modListHeight)
		track := lr.modsScrollTrack
		thumbHeight := max(pt.s(28), track.h*modListHeight/(modListHeight+v.maxScroll()))
		lr.modsScrollThumb = rect{track.x, track.y + (track.h-thumbHeight)*v.scrollOffset()/v.maxScroll(), track.w, thumbHeight}
	}
	// GDI+ clips row artwork to the same fixed viewport used by hit testing.
	clip := lr.modsViewport
	procGdipSetClipRectI.Call(pt.g, uintptr(ir(clip.x)), uintptr(ir(clip.y)), uintptr(ir(clip.w)), uintptr(ir(clip.h)), 0)
	for i, row := range v.listItems() {
		y := float32(160) + float32(i)*modListRowStep - v.scrollOffset()
		r := pt.rectL(64, y, rowWidth, modListRowHeight)
		visible := intersectRect(r, lr.modsViewport)
		if visible.h <= 0 {
			continue
		}
		hover := hvModsRowBase + hoverKind(i)
		base := white(0x0B)
		if !v.loadError && (st.hover == hover || st.pressed == hover) {
			base = white(0x16)
		}
		pt.fillRound(r, pt.s(10), base)
		if !v.loadError {
			lr.modsRows = append(lr.modsRows, modRowRegion{visible, i})
		}
		check := pt.rectL(82, y+22, 24, 24)
		textColor, borderColor := white(0xF0), white(0x65)
		if v.loadError {
			textColor, borderColor = white(0x70), white(0x30)
		}
		checked := row.action == hvModsHost && v.selection.host || row.action == hvModsChinese && v.selection.chinese
		if checked && !v.loadError {
			pt.fillRound(check, pt.s(5), colGold)
			pt.thickLine(check.x+pt.s(5), check.y+pt.s(12), check.x+pt.s(10), check.y+pt.s(17), pt.s(2.5), colTextDark)
			pt.thickLine(check.x+pt.s(10), check.y+pt.s(17), check.x+pt.s(19), check.y+pt.s(6), pt.s(2.5), colTextDark)
		} else {
			pt.strokeRoundOver(check, pt.s(5), pt.s(1.5), borderColor, base)
		}
		pt.text(row.title, pt.rectL(123, y+12, 452, 30), 17, fontStyleBold, textColor, stringAlignNear, stringAlignCenter)
		pt.text(row.purpose, pt.rectL(123, y+46, rowWidth-92, 25), 12.5, fontStyleRegular, colPanelText, stringAlignNear, stringAlignCenter)
		pt.text(row.order, pt.rectL(621, y+16, rowWidth-579, 25), 12, fontStyleRegular, colGold, stringAlignFar, stringAlignCenter)
	}
	procGdipResetClip.Call(pt.g)
	if lr.modsScrollTrack.h > 0 {
		pt.fillRound(lr.modsScrollTrack, pt.s(7), white(0x0F))
		color := white(0x60)
		if st.hover == hvModsScrollThumb || st.pressed == hvModsScrollThumb {
			color = colGold
		}
		pt.fillRound(lr.modsScrollThumb, pt.s(7), color)
	}
	pt.text("加载顺序由依赖决定：先加载框架，再加载中文输入支持。", pt.rectL(64, 360, 832, 24), 12.5, fontStyleRegular, colPanelText, stringAlignNear, stringAlignCenter)
	pt.text("设置仅在下次游戏启动生效；当前运行中的游戏保持现有加载状态。", pt.rectL(64, 384, 832, 24), 12.5, fontStyleRegular, colPanelText, stringAlignNear, stringAlignCenter)
	message, messageColor := v.message, colGreen
	if v.messageErr {
		messageColor = colNoteErr
	} else if v.selection != v.saved {
		message, messageColor = "有未保存的修改；返回将放弃这些修改", colAmber
	}
	for i, line := range wrapText(message, 540, 12.5) {
		if i > 1 {
			break
		}
		pt.text(line, pt.rectL(64, 429+float32(i)*20, 540, 22), 12.5, fontStyleRegular, messageColor, stringAlignNear, stringAlignCenter)
	}
	if v.loadError {
		lr.modsReset = pt.rectL(668, 437, 228, 42)
		pt.overlayButton(lr.modsReset, overlayButton{label: "重置为全部关闭", primary: true}, st.hover == hvModsReset, st.pressed == hvModsReset)
	} else {
		lr.modsSave = pt.rectL(724, 437, 172, 42)
		pt.overlayButton(lr.modsSave, overlayButton{label: "保存设置", primary: true}, st.hover == hvModsSave, st.pressed == hvModsSave)
	}
}
