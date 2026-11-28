package dungeon

import (
	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
	"fmt"
	"strings"
)

const ClassExperienceDungeon uint32 = 7142

func IsClassExperience(c catalog.DungeonCatalog, id uint32) bool {
	d, ok := c.Dungeons[id]
	return ok && id == ClassExperienceDungeon &&
		strings.EqualFold(strings.ReplaceAll(d.Script.Path, "\\", "/"), "dungeon/cataclysm/changeclass/7142_changeclass.dgn")
}

// The native trial owns its temporary actor, skills and training targets.
// Only its source room and loading/return transport belong to the server.
func SelectClassExperience(c catalog.DungeonCatalog, r protocol.DungeonSelection) (*Session, error) {
	if !IsClassExperience(c, r.ID) {
		return nil, fmt.Errorf("invalid native class experience selection")
	}
	d := c.Dungeons[r.ID]
	if len(d.Mazes) != 1 || d.Mazes[0].Quest != 0 || len(d.Mazes[0].Pending) != 0 {
		return nil, fmt.Errorf("class experience requires its resolved source maze")
	}
	d.NoFatigue = true
	return newSession(c, d, d.Mazes[0])
}
