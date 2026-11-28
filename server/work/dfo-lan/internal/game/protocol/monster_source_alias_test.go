package protocol

import (
	"encoding/binary"
	"testing"
)

func TestBossRenderAliasKeepsWireAndBusinessIdentitySeparate(t *testing.T) {
	for render, source := range bossRenderSourceTemplates {
		m := DungeonMonster{Entity: 4096, Template: render, Level: 100, Rank: 3, Team: 100}
		if m.SourceTemplate() != source {
			t.Fatalf("render %d lost source %d", render, source)
		}
		body, err := StartMap(StartMapState{Map: 1, Monsters: []DungeonMonster{m}})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for i := 0; i+6 <= len(body); i++ {
			if binary.LittleEndian.Uint16(body[i:]) == m.Entity && binary.LittleEndian.Uint32(body[i+2:]) == render {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("render %d absent from serialized spawn", render)
		}
		m.APC = true
		if m.SourceTemplate() != render {
			t.Fatal("APC identity incorrectly aliased")
		}
	}
	ordinary := DungeonMonster{Template: 424242}
	if ordinary.SourceTemplate() != 424242 {
		t.Fatal("ordinary identity changed")
	}
}
