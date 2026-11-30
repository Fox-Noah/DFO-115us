package dungeon

import (
	"slices"
	"testing"

	"dfolan/internal/catalog"
	"dfolan/internal/game/protocol"
)

func TestSharedRoomAndPersonalDropIdentities(t *testing.T) {
	leader := &Session{
		Room:       catalog.DungeonRoom{Map: 10},
		Monsters:   []protocol.DungeonMonster{{Entity: 4096}},
		NextEntity: 4097,
	}
	leader.SharedEntities = NewSharedEntities(leader)
	follower := &Session{SharedEntities: leader.SharedEntities}
	leaderDrops, err := leader.AllocateDropEntities(2)
	if err != nil {
		t.Fatal(err)
	}
	room, err := leader.SharedEntities.room(20, 2)
	if err != nil {
		t.Fatal(err)
	}
	followerDrops, err := follower.AllocateDropEntities(1)
	if err != nil {
		t.Fatal(err)
	}
	again, err := follower.SharedEntities.room(20, 2)
	if err != nil || !slices.Equal(room, again) {
		t.Fatalf("different shared room roster: %v / %v, err %v", room, again, err)
	}
	ids := append(append(leaderDrops, room...), followerDrops...)
	slices.Sort(ids)
	if len(slices.Compact(ids)) != 5 {
		t.Fatalf("duplicate shared entity identity: %v", ids)
	}
	if _, err := follower.SharedEntities.room(20, 1); err == nil {
		t.Fatal("accepted a room roster with a different size")
	}
}
