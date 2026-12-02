// gui_render_test.go — 图形界面的离线渲染测试。
//
// 只调用 renderPreview 把各关键状态画成 PNG（写入 build/preview/），不创建
// 窗口、不触碰任何进程与端口。WM_PAINT 与这里共用 drawSurface，因此预览
// 与真实窗口的画面一致；构建入口的 go test 顺带产出视觉审查材料。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestRenderUIPreviews(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("GDI+ 离线渲染仅限 Windows")
	}
	as := newUIAssets()
	if err := as.start(); err != nil {
		t.Fatalf("GDI+ 初始化失败: %v", err)
	}
	defer as.stop()

	dir := filepath.Join("build", "preview")
	if target := os.Getenv("DNF_LAUNCHER_PREVIEW_DIR"); target != "" {
		dir = target
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建预览目录失败: %v", err)
	}

	base := func() *uiState {
		return &uiState{
			srv:      srvRunning,
			cli:      cliNone,
			noteTill: time.Now().Add(-time.Minute),
			now:      time.Now(),
			ver:      "115US 本地环境 · " + appName + " " + releaseTag,
		}
	}

	states := []struct {
		name string
		st   *uiState
	}{
		{"01-idle-server-ready", base()},
		{"02-idle-server-stopped", func() *uiState {
			st := base()
			st.srv = srvStopped
			st.note = "服务端未运行，点击「开始游戏」将自动拉起"
			st.noteTill = time.Now().Add(time.Hour)
			return st
		}()},
		{"03-hover-start", func() *uiState {
			st := base()
			st.hover = hvMain
			return st
		}()},
		{"04-starting-62", func() *uiState {
			st := base()
			st.srv = srvStarting
			st.cli = cliLaunching
			st.busy = opStart
			st.stage = "正在启动数据库与游戏服务端"
			st.detail = "服务端装载 · 物品与交易已就绪（已完成 30 项，67s）"
			st.progress = 62
			return st
		}()},
		{"04b-starting-late-domains", func() *uiState {
			st := base()
			st.srv = srvStarting
			st.cli = cliLaunching
			st.busy = opStart
			st.stage = "正在启动数据库与游戏服务端"
			label, pct, steps, _ := parseGatewayBootProgress("PVF memory stage=scenes elapsed=70s\nPVF roster backgrounds prepared: tickets=7\nPVF item shops prepared: shops=20\n")
			st.detail = fmt.Sprintf("服务端装载 · %s（已完成 %d 项，85s）", label, steps)
			st.progress = pct
			return st
		}()},
		{"05-in-game", func() *uiState {
			st := base()
			st.cli = cliRunning
			st.note = "游戏客户端已启动"
			st.noteTill = time.Now().Add(time.Hour)
			return st
		}()},
		{"06-in-game-hover-close", func() *uiState {
			st := base()
			st.cli = cliRunning
			st.hover = hvMain
			return st
		}()},
		{"07-closing-game", func() *uiState {
			st := base()
			st.cli = cliClosing
			st.busy = opStopGame
			st.stage = "正在请求游戏退出"
			st.progress = 40
			return st
		}()},
		{"08-confirm-restart", func() *uiState {
			st := base()
			st.cli = cliRunning
			st.overlay = confirmRestartOverlay()
			return st
		}()},
		{"09-running-body", func() *uiState {
			st := base()
			st.cli = cliRunning
			return st
		}()},
		{"09b-three-buttons", func() *uiState {
			// Three buttons is the widest the overlay ever lays out; it is the
			// case that used to overflow the panel's left edge.
			st := base()
			st.cli = cliRunning
			st.overlay = &overlay{
				title: "关闭启动器",
				lines: []string{"关闭启动器会一并停止本地环境。"},
				buttons: []overlayButton{
					{label: "最小化到后台", action: actCancel},
					{label: "关闭", primary: true, action: actCancel},
					{label: "取消", action: actCancel},
				},
			}
			return st
		}()},
		{"10-error-panel", func() *uiState {
			st := base()
			st.srv = srvStopped
			st.overlay = errorOverlay("运行环境检查未通过", []string{
				"缺少客户端核心文件 DFO.exe　→ 确认客户端目录选对了，且该目录是完整的 115 级客户端",
				"缺少 PostgreSQL 便携组件（pg_ctl.exe）：Server/tools/pg/pgsql/bin　→ Server\\tools\\pg 不在版本控制内，需重新取得或由启动器修复通道补取",
			})
			return st
		}()},
		{"13-updating-server-data", func() *uiState {
			st := base()
			st.cli = cliRunning
			st.busy = opRefreshData
			st.stage = "正在更新服务器数据"
			st.detail = "正在读取本包PVF并增量更新装备数据"
			return st
		}()},
		{"14-updated-server-data", func() *uiState {
			st := base()
			st.note = "装备数据更新完成：变更 3，移除 1，沿用 10000"
			st.noteTill = time.Now().Add(time.Hour)
			return st
		}()},
		{"11-restarting", func() *uiState {
			st := base()
			st.srv = srvRestarting
			st.busy = opRestart
			st.stage = "正在重启服务端"
			st.progress = 55
			return st
		}()},
		{"15-mod-manager-disabled", func() *uiState {
			st := base()
			st.mods = &modManagerView{}
			return st
		}()},
		{"16-mod-manager-enabled-unsaved", func() *uiState {
			st := base()
			st.cli = cliRunning
			st.mods = &modManagerView{selection: modSelection{host: true, chinese: true}}
			return st
		}()},
		{"17-mod-manager-config-error", func() *uiState {
			st := base()
			st.mods = &modManagerView{loadError: true, messageErr: true, message: "中文输入支持需要客户端插件框架，请重置后重新选择"}
			return st
		}()},
		{"18-mod-manager-saved", func() *uiState {
			st := base()
			m := modSelection{host: true, chinese: true}
			st.mods = &modManagerView{selection: m, saved: m, message: "设置已保存，下次游戏启动生效"}
			return st
		}()},
	}

	for _, s := range states {
		file := filepath.Join(dir, s.name+".png")
		if err := renderPreview(as, s.st, 960, 540, file); err != nil {
			t.Fatalf("渲染 %s: %v", s.name, err)
		}
		t.Logf("rendered %s", file)
	}

	// 高 DPI（150%）抽查同一状态，确认缩放排版不破碎。
	if err := renderPreview(as, states[3].st, 1440, 810, filepath.Join(dir, "12-starting-62@150dpi.png")); err != nil {
		t.Fatalf("渲染高 DPI 预览: %v", err)
	}
	if err := renderPreview(as, states[len(states)-4].st, 1440, 810, filepath.Join(dir, "19-mod-manager@150dpi.png")); err != nil {
		t.Fatalf("渲染管理页高 DPI 预览: %v", err)
	}
}

func TestModManagerRenderedHitRegions(t *testing.T) {
	as := newUIAssets()
	if err := as.start(); err != nil {
		t.Fatal(err)
	}
	defer as.stop()
	for _, size := range []struct{ w, h int }{{960, 540}, {1440, 810}} {
		a := &app{p: paths{clientDir: t.TempDir()}, dpi: float32(size.w) / 960}
		st := &uiState{mods: &modManagerView{}}
		lr, err := renderPreviewWithRegions(as, st, size.w, size.h, filepath.Join(t.TempDir(), "hit-regions.png"))
		if err != nil {
			t.Fatal(err)
		}
		a.regions = *lr
		if !lr.hasMods || lr.hasOverlay {
			t.Fatal("管理页命中模式错误")
		}
		for _, target := range []struct {
			r    rect
			want hoverKind
		}{{lr.modsRows[0].region, hvModsRowBase}, {lr.modsRows[1].region, hvModsRowBase + 1}, {lr.modsSave, hvModsSave},
			{lr.modsBack, hvModsBack}, {lr.close, hvClose}, {lr.min, hvMin}} {
			if got := a.hitRegion(target.r.x+target.r.w/2, target.r.y+target.r.h/2); got != target.want {
				t.Fatalf("真实绘制命中错误: got %d want %d", got, target.want)
			}
		}
		a.openModManager()
		chineseRegion := lr.modsRows[1].region
		a.onClick(a.hitRegion(chineseRegion.x+10*a.dpi, chineseRegion.y+10*a.dpi))
		if !a.mods.selection.chinese || !a.mods.selection.host {
			t.Fatal("中文输入卡片点击没有接到实际依赖联动")
		}
		a.onClick(a.hitRegion(lr.modsSave.x+10*a.dpi, lr.modsSave.y+10*a.dpi))
		if got, err := readModSelection(a.p.clientDir); err != nil || got != a.mods.selection {
			t.Fatalf("保存按钮没有接到配置持久化: %+v %v", got, err)
		}
		st.mods = &modManagerView{loadError: true}
		lr, err = renderPreviewWithRegions(as, st, size.w, size.h, filepath.Join(t.TempDir(), "error-regions.png"))
		if err != nil {
			t.Fatal(err)
		}
		a.regions = *lr
		if len(lr.modsRows) != 0 || lr.modsSave.w != 0 || lr.modsReset.w == 0 {
			t.Fatal("错误页必须屏蔽选择和保存，只保留明确重置入口")
		}
		if got := a.hitRegion(lr.modsReset.x+10*a.dpi, lr.modsReset.y+10*a.dpi); got != hvModsReset {
			t.Fatal("重置入口未接入命中")
		}
		a.onEscape()
		if a.mods != nil {
			t.Fatal("Escape 应返回主页")
		}
	}
}

func offlineModListItems(count int) []modListItem {
	items := make([]modListItem, count)
	for i := range items {
		items[i] = modListItem{title: fmt.Sprintf("离线列表条目 %02d", i+1), purpose: "仅用于检查固定视口的列表绘制与滚动，不会新增或加载模组。", order: fmt.Sprintf("列表顺序 %d", i+1)}
	}
	return items
}

func TestModListScrollPreviews(t *testing.T) {
	as := newUIAssets()
	if err := as.start(); err != nil {
		t.Fatal(err)
	}
	defer as.stop()
	dir := os.Getenv("DNF_LAUNCHER_PREVIEW_DIR")
	if dir == "" {
		dir = filepath.Join("build", "preview")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, point := range []struct {
		name  string
		ratio float32
	}{{"top", 0}, {"middle", .45}, {"bottom", 1}} {
		for _, size := range []struct {
			w, h   int
			suffix string
		}{{960, 540, ""}, {1440, 810, "@150dpi"}} {
			v := &modManagerView{items: offlineModListItems(12)}
			v.setScroll(v.maxScroll() * point.ratio)
			file := filepath.Join(dir, "20-list-scroll-"+point.name+size.suffix+".png")
			if err := renderPreview(as, &uiState{mods: v}, size.w, size.h, file); err != nil {
				t.Fatal(err)
			}
			t.Logf("rendered %s", file)
		}
	}
}

func TestModListScrollWindowInputRouting(t *testing.T) {
	as := newUIAssets()
	if err := as.start(); err != nil {
		t.Fatal(err)
	}
	defer as.stop()
	for _, scale := range []float32{1, 1.5} {
		v := &modManagerView{items: offlineModListItems(12)}
		lr, err := renderPreviewWithRegions(as, &uiState{mods: v}, int(960*scale), int(540*scale), filepath.Join(t.TempDir(), "route.png"))
		if err != nil {
			t.Fatal(err)
		}
		a := &app{mods: v, dpi: scale, regions: *lr}
		point := func(x, y float32) uintptr { return uintptr(uint32(uint16(int16(x))) | uint32(uint16(int16(y)))<<16) }
		x, y := lr.modsScrollThumb.x+lr.modsScrollThumb.w/2, lr.modsScrollThumb.y+lr.modsScrollThumb.h/2
		a.onButtonDown(point(x, y))
		if !a.modScrollDragging {
			t.Fatal("窗口鼠标按下没有接入滑块拖动")
		}
		a.onMouseMove(point(x, lr.modsScrollTrack.y+lr.modsScrollTrack.h))
		if v.scrollOffset() != v.maxScroll() {
			t.Fatal("窗口鼠标移动没有接入滚动偏移")
		}
		a.onButtonUp(point(x, y))
		if a.modScrollDragging {
			t.Fatal("窗口鼠标松开没有结束拖动")
		}
	}
}

func TestModListScrollClippingAndHit(t *testing.T) {
	as := newUIAssets()
	if err := as.start(); err != nil {
		t.Fatal(err)
	}
	defer as.stop()
	for _, scale := range []float32{1, 1.5} {
		for _, count := range []int{0, 1, 2, 3, 12} {
			v := &modManagerView{items: offlineModListItems(count)}
			for _, ratio := range []float32{0, .5, 1} {
				v.setScroll(v.maxScroll() * ratio)
				lr, err := renderPreviewWithRegions(as, &uiState{mods: v}, int(960*scale), int(540*scale), filepath.Join(t.TempDir(), "list.png"))
				if err != nil {
					t.Fatal(err)
				}
				a := &app{dpi: scale, mods: v, regions: *lr}
				if (lr.modsScrollTrack.h > 0) != (count > 2) {
					t.Fatalf("滚动条溢出规则: rows=%d", count)
				}
				if count <= 2 && v.scrollOffset() != 0 {
					t.Fatal("短列表不应滚动")
				}
				for _, row := range lr.modsRows {
					clip := intersectRect(row.region, lr.modsViewport)
					if clip != row.region || row.region.h <= 0 {
						t.Fatal("行命中超出视口")
					}
					if got := a.hitRegion(row.region.x+row.region.w/2, row.region.y+row.region.h/2); got != hvModsRowBase+hoverKind(row.index) {
						t.Fatal("偏移后行索引命中错误")
					}
				}
				for _, y := range []float32{lr.modsViewport.y - 1, lr.modsViewport.y + lr.modsViewport.h + 1} {
					if got := a.hitRegion(lr.modsViewport.x+20*scale, y); got >= hvModsRowBase {
						t.Fatal("裁剪外不能命中行")
					}
				}
				if count > 2 {
					if !lr.modsScrollTrack.hit(lr.modsScrollThumb.x, lr.modsScrollThumb.y) || lr.modsScrollThumb.y+lr.modsScrollThumb.h > lr.modsScrollTrack.y+lr.modsScrollTrack.h+.01 {
						t.Fatal("滑块超出轨道")
					}
				}
			}
		}
	}
}
