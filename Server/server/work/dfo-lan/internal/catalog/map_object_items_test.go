package catalog

import (
	"dfolan/internal/catalog/pvf"
	"testing"
)

func TestMapObjectItemsKeepNativeIndexAndMazeScope(t *testing.T) {
	parse := func(text string) ScriptRecord {
		cells, err := pvf.ParseScriptText([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return ScriptRecord{Path: "fixture", Cells: cells}
	}
	script := parse("#PVF_File\n[special passive object]\n\t10\t1\t2\t0\t1\n\t[trap]\n\t123\t1\t1\t1\t-1\t11\t3\t4\t0\t2\n\t[monster]\n\t202\t1\t1\t1\t1\n\t[item]\n\t0\t1\t-1\t-1\t-1\t12\t5\t6\t0\t1\n\t[hellparty]\n\t1\t100\t1\n\t[/hellparty]\n\t13\t7\t8\t0\t1\n\t[item]\n\t1\t2\t-1\t-1\t-1\n[/special passive object]\n")
	rows, err := ParseMapObjectItems(script)
	if err != nil || len(rows) != 2 || rows[0] != (MapObjectItemSource{0, 0, 1}) || rows[1] != (MapObjectItemSource{1, 1, 2}) {
		t.Fatalf("indices: %+v %v", rows, err)
	}
	d := DungeonDefinition{Script: parse("#PVF_File\n[maze info]\n[special passive object item]\n\t0\t-1\t1\t3341\t1500\n[/special passive object item]\n[maze info]\n[special passive object item]\n\t0\t-1\t1\t3339\t6000\n[/special passive object item]\n")}
	for maze, want := range []uint32{3341, 3339} {
		pools, err := MapObjectItemPools(d, byte(maze))
		if err != nil || len(pools[0]) != 1 || pools[0][0].Template != want {
			t.Fatalf("maze %d: %+v %v", maze, pools, err)
		}
	}
	// Missing ordinary-maze copy can use a unanimous common material group;
	// a differing quest declaration must not become an ordinary reward.
	d.Script = parse("#PVF_File\n[maze info]\n[maze info]\n[special passive object item]\n\t0\t-1\t1\t3341\t1500\n[/special passive object item]\n[maze info]\n[special passive object item]\n\t0\t-1\t1\t3341\t1500\n[/special passive object item]\n")
	d.Script.Cells = append(d.Script.Cells, pvf.Token{Type: 3, Text: "[maze info]"}, pvf.Token{Type: 3, Text: "[special passive object item]"}, pvf.Token{Type: 0, Value: 1}, pvf.Token{Type: 0, Value: -1}, pvf.Token{Type: 0, Value: 1}, pvf.Token{Type: 0, Value: 3339}, pvf.Token{Type: 0, Value: 6000}, pvf.Token{Type: 3, Text: "[/special passive object item]"})
	pools, err := MapObjectItemPools(d, 0)
	if err != nil || len(pools) != 1 || len(pools[0]) != 1 || pools[0][0].Template != 3341 {
		t.Fatal("missing common material group", pools, err)
	}
	d.Script.Cells[len(d.Script.Cells)-11].Value = 3339
	pools, err = MapObjectItemPools(d, 0)
	if err != nil || len(pools) != 0 {
		t.Fatal("quest-only conflict leaked into ordinary maze", pools, err)
	}
	script.Cells = script.Cells[:len(script.Cells)-3]
	if _, err := ParseMapObjectItems(script); err == nil {
		t.Fatal("accepted truncated object payload")
	}
}
