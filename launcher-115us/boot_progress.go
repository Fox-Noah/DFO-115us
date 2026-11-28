package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Milestones follow PreparePVFCatalogs and prepareRuntime. Each named operation
// owns its part of the bar; log volume and cold/hot cache paths cannot fill the
// budget reserved for later operations. Only the owned listening port earns 94%.
var gatewayBootMilestones = []struct {
	mark, label string
	pct         int
}{
	{"PVF memory stage=source-open", "数据源已打开", 33},
	{"PVF joint item catalogs prepared", "物品联合目录已就绪", 38},
	{"PVF characters prepared", "角色目录已就绪", 39},
	{"PVF cashshop prepared", "商城目录已就绪", 40},
	{"PVF world prepared", "世界与区域已就绪", 41},
	{"PVF quests prepared", "任务目录已就绪", 42},
	{"PVF progression prepared", "成长规则已就绪", 43},
	{"PVF tutorial prepared", "教程流程已就绪", 44},
	{"PVF item periods prepared", "物品期限已就绪", 45},
	{"PVF skin storage prepared", "皮肤仓库已就绪", 46},
	{"PVF equipment journal prepared", "装备日志已就绪", 47},
	{"PVF equipment creation costs prepared", "装备制作费用已就绪", 48},
	{"PVF equipment transform system prepared", "装备转换与点数规则已就绪", 49},
	{"PVF memory stage=base-rules", "基础规则已就绪", 49},
	{"PVF learning prepared", "技能学习已就绪", 50},
	{"PVF random options prepared", "随机属性已就绪", 51},
	{"PVF oath grades prepared", "誓约等级已就绪", 52},
	{"PVF account vault prepared", "账号金库已就绪", 53},
	{"PVF memory stage=equipment-rules", "装备规则已就绪", 53},
	{"PVF loot prepared", "掉落目录已就绪", 55},
	{"PVF item index prepared", "物品索引已就绪", 56},
	{"PVF max level reward prepared", "满级奖励已就绪", 56},
	{"PVF equipment disjoint prepared", "装备分解已就绪", 57},
	{"PVF emblem compound prepared", "徽章合成已就绪", 57},
	{"PVF avatar disjoint prepared", "时装分解已就绪", 58},
	{"PVF avatar emblem rules prepared", "时装徽章已就绪", 58},
	{"PVF avatar socket devices prepared", "时装镶嵌已就绪", 59},
	{"PVF avatar recast prepared", "时装重铸已就绪", 60},
	{"PVF prices prepared", "物价表已就绪", 61},
	{"PVF materials prepared", "材料表已就绪", 61},
	{"PVF boosters prepared", "道具效果已就绪", 62},
	{"PVF memory stage=item-commerce", "物品与交易已就绪", 62},
	{"PVF enhancements prepared", "强化规则已就绪", 63},
	{"PVF knight shields prepared", "骑士盾牌已就绪", 64},
	{"PVF projection cache stored domain=ordinary-equipment", "普通装备掉落池已就绪", 65},
	{"PVF projection cache hit domain=ordinary-equipment", "普通装备掉落池已就绪", 65},
	{"PVF projection cache stored domain=hell-party-equipment", "深渊装备掉落池已就绪", 66},
	{"PVF projection cache hit domain=hell-party-equipment", "深渊装备掉落池已就绪", 66},
	{"PVF equipment selection prepared", "装备遴选已就绪", 67},
	{"PVF lazy equipment prepared", "装备目录已就绪", 68},
	{"PVF entry town prepared", "城镇场景已就绪", 69},
	{"PVF full dungeons prepared", "地下城场景已就绪", 71},
	{"PVF training dungeons prepared", "训练场景已就绪", 72},
	{"PVF tutorial dungeons prepared", "教程场景已就绪", 73},
	{"PVF memory stage=scenes", "场景数据已就绪", 73},
	{"PVF adventure prepared", "冒险团数据已就绪", 74},
	{"PVF recommended dungeons prepared", "推荐地下城已就绪", 75},
	{"PVF season rules prepared", "赛季规则已就绪", 76},
	{"PVF Odyssey journal routes prepared", "奥德赛路线已就绪", 77},
	{"PVF roster backgrounds prepared", "角色背景已就绪", 78},
	{"PVF fame rules prepared", "名望规则已就绪", 79},
	{"PVF attendance 331 prepared", "签到规则已就绪", 80},
	{"PVF honeytime 313 prepared", "在线奖励规则已就绪", 80},
	{"PVF extradrop 1093 prepared", "额外掉落规则已就绪", 80},
	{"PVF oracle685 prepared", "奖励规则已就绪", 81},
	{"PVF arad pass prepared", "通行证规则已就绪", 81},
	{"PVF Starter Boost prepared", "成长活动规则已就绪", 81},
	{"PVF equipment awakening prepared", "装备觉醒已就绪", 82},
	{"PVF sole equipment prepared", "装备品质规则已就绪", 83},
	{"PVF item shops prepared", "道具商店已就绪", 84},
	{"PVF boxes prepared", "道具礼盒已就绪", 85},
	{"PVF selection boxes prepared", "自选礼盒已就绪", 86},
	{"PVF lotteries discovered", "抽奖池已就绪", 87},
	{"PVF layer revisits prepared", "层数重返规则已就绪", 88},
	{"PVF script warps prepared", "脚本传送已就绪", 89},
	{"PVF terminal scenes prepared", "终端场景已就绪", 89},
	{"PVF tournament quest arenas prepared", "竞技任务场已就绪", 89},
	{"PVF towers prepared", "塔层数据已就绪", 90},
	{"PVF Hell Party rules prepared", "深渊规则已就绪", 90},
	{"PVF Hell Party maps prepared", "深渊地图已就绪", 90},
	{"PVF maze rates prepared", "迷宫概率已就绪", 91},
	{"PVF mine rewards prepared", "矿洞奖励已就绪", 91},
	{"PVF Black Purgatory prepared", "黑狱奖励已就绪", 91},
	{"PVF clear cube prepared", "晶体规则已就绪", 91},
	{"PVF Odyssey growth prepared", "奥德赛成长已就绪", 92},
	{"PVF Odyssey chapters prepared", "奥德赛章节已就绪", 92},
	{"PVF Odyssey chapter drop prepared", "奥德赛掉落已就绪", 92},
	{"PVF Odyssey currency prepared", "奥德赛货币已就绪", 92},
	{"PVF Odyssey creation weapons prepared", "奥德赛武器已就绪", 92},
	{"PVF apocalypse prepared", "团本数据已就绪", 92},
	{"PVF bakal raid prepared", "团本地图已就绪", 92},
	{"PVF attunement prepared", "调谐规则已就绪", 92},
	{"PVF candidate catalogs prepared in", "数据目录已全部就绪", 93},
	{"PVF memory stage=catalogs-prepared", "数据目录已全部就绪", 93},
	{"PVF memory stage=import-collected", "导入内存已整理，正在初始化服务", 93},
}

func gatewayMarkMatches(line, mark string) bool {
	i := strings.Index(line, mark)
	if i < 0 {
		return false
	}
	end := i + len(mark)
	return end == len(line) || strings.ContainsRune(" :\t\r", rune(line[end]))
}

// Cache misses describe current work but earn no completion percentage.
func gatewayBootActivity(line string) string {
	switch {
	case strings.Contains(line, "PVF archive metadata cache miss"):
		return "正在读取数据源元数据"
	case strings.Contains(line, "PVF derived item cache miss"), strings.Contains(line, "PVF derived item cache rejected"):
		return "正在重建物品目录"
	case strings.Contains(line, "PVF derived item cache hit"):
		return "正在载入物品缓存"
	}
	return ""
}

func isGatewayBootMark(line string) bool {
	if gatewayBootActivity(line) != "" {
		return true
	}
	for _, m := range gatewayBootMilestones {
		if gatewayMarkMatches(line, m.mark) {
			return true
		}
	}
	return false
}

func gatewayBootLabel(line string) string {
	for _, m := range gatewayBootMilestones {
		if gatewayMarkMatches(line, m.mark) {
			return m.label
		}
	}
	return gatewayBootActivity(line)
}

func parseGatewayBootProgress(data string) (label string, pct, steps int, ok bool) {
	pct = pctStore
	seen := make(map[string]bool)
	lines := strings.Split(data, "\n")
	// The writer may still be appending the last line. Wait for its newline.
	for _, line := range lines[:len(lines)-1] {
		if activity := gatewayBootActivity(line); activity != "" {
			label, ok = activity, true
		}
		for _, m := range gatewayBootMilestones {
			if !gatewayMarkMatches(line, m.mark) {
				continue
			}
			// Hot/cold aliases and aggregate markers for the same task count once.
			if !seen[m.label] {
				seen[m.label] = true
				steps++
				if m.pct >= pct {
					label = m.label
				}
			}
			if m.pct > pct {
				pct = m.pct
			}
			ok = true
		}
	}
	return
}

func gatewayBootMark(p paths, launchStart time.Time) (label string, pct, steps int, ok bool) {
	root := filepath.Join(p.serverDir, "server", "work", "dfo-lan", "runtime")
	dir := newestSessionDirectory(root, launchStart.Add(-3*time.Second), "gateway.err")
	if dir == "" {
		return "", pctStore, 0, false
	}
	path := filepath.Join(dir, "gateway.err")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", pctStore, 0, false
	}
	return parseGatewayBootProgress(string(data))
}
