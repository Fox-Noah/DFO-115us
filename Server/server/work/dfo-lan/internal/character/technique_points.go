package character

// VP（技能进化点）解锁规则 —— 2026-10-27 用户裁定：
// 从 20 级开始解锁，每 20 级提供 1 点，满级共 5 点
// （20/40/60/80/100 级各 1 点）。进化20级开启，突破在1次觉醒后开启。
const (
	techniquePointStartLevel = 20
	techniquePointStep       = 20
	techniquePointMaximum    = 5
)

// TechniquePointsForLevel 返回该等级应得的 VP 点数。
func TechniquePointsForLevel(level byte) byte {
	if level < techniquePointStartLevel {
		return 0
	}
	points := int(level-techniquePointStartLevel)/techniquePointStep + 1
	if points > techniquePointMaximum {
		points = techniquePointMaximum
	}
	return byte(points)
}
