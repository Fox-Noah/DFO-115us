package main

import (
	"dfolan/internal/catalog"
	"dfolan/internal/dungeon"
	"fmt"
	"log"
	"sort"
	"strings"
)

// logMazeChance 把「哪些副本按权重掷骰选图、每张图各占多少」念出来。
//
// 这条日志是刻意的：官方权重是按长期反复刷取的生态设计的，小深渊那组我们对它做了
// 改写（见 configs/dungeons.maze-chance-rates.json 里的 source_rates / rates）。
// 不念出来，以后有人拿这份表的数字去对官方数据，就会误判成「客户端表读错了」。
func logMazeChance(c *catalog.DungeonCatalog) {
	if c == nil {
		return
	}
	ids := make([]uint32, 0, 4)
	for id, d := range c.Dungeons {
		if len(d.MazeChanceRates) > 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		rates := c.Dungeons[id].MazeChanceRates
		var total uint64
		for _, w := range rates {
			total += uint64(w)
		}
		parts := make([]string, 0, len(rates))
		for i, w := range rates {
			parts = append(parts, fmt.Sprintf("maze %d %.4f%%", i, 100*float64(w)/float64(total)))
		}
		log.Printf("dungeon %d rolls its maze by [maze chance rate]: %s", id, strings.Join(parts, " · "))
	}
	if len(ids) > 0 {
		log.Printf("%d dungeon(s) pick the maze by weight; every other dungeon keeps the lowest-index rule", len(ids))
	}
}

// noteMazeEntry 把「这次进的是哪张 maze、加载的是哪张地图」写进 gateway.err。
//
// 选图改成按权重掷骰之后，「到底有没有进到 special 那张图」不该只能靠掉落去反推
// —— 2% 的概率下，日志是唯一能当场回答它的东西。
func noteMazeEntry(s *dungeon.Session) {
	if s == nil {
		return
	}
	log.Printf("dungeon %d entry: maze %d -> map %d", s.Definition.ID, s.Maze.Index, s.Room.Map)
}
