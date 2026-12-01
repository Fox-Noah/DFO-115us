package loot

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/inventory"
	"os"
	"strings"
	"testing"
)

// Opt-in readback uses the actual packed archive and the production award
// consumer, rather than validating only the authoring JSON.
func TestWorldEquipmentNativeAwards(t *testing.T) {
	path := os.Getenv("DFO_WORLD_EQUIPMENT_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_WORLD_EQUIPMENT_ARCHIVE for packed world equipment awards")
	}
	a, err := pvf.OpenReadOnly(pvf.Options{Path: path, MaxBytes: 1 << 30}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	p, err := catalog.ReadWorldEquipmentPolicy(a)
	if err != nil || p == nil {
		t.Fatalf("packed policy: %v", err)
	}
	stackables, err := catalog.ResolveScript(a, "list/stackable.lst")
	if err != nil {
		t.Fatal(err)
	}
	stackRows, err := catalog.ParseIndex(stackables.Cells)
	if err != nil {
		t.Fatal(err)
	}
	carriers := 0
	for _, row := range stackRows {
		if row.ID == 199990001 || row.ID == 199990002 {
			if _, err := catalog.ResolveScript(a, row.Path); err != nil {
				t.Fatal(err)
			}
			carriers++
		}
	}
	if carriers != 2 {
		t.Fatal("preview carriers not registered")
	}
	s, err := catalog.ResolveScript(a, "list/equipment.lst")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := catalog.ParseIndex(s.Cells)
	if err != nil {
		t.Fatal(err)
	}
	wanted := map[uint32]bool{}
	definitions := map[uint32]catalog.WorldEquipment{}
	for _, item := range p.Equipment {
		wanted[item.ID] = true
		definitions[item.ID] = item
	}
	index := catalog.ItemIndex{Source: a.Snapshot(), Items: map[uint32]catalog.ItemIndexEntry{}, IndexHashes: map[string]string{"list/equipment.lst": s.SHA256}}
	for _, r := range rows {
		if !wanted[r.ID] {
			continue
		}
		name := r.Path
		if !strings.HasPrefix(name, "equipment/") {
			name = "equipment/" + name
		}
		index.Items[r.ID] = catalog.ItemIndexEntry{ID: r.ID, Path: name, Kind: "equipment"}
	}
	if len(index.Items) != len(wanted) {
		t.Fatalf("bound %d of %d candidates", len(index.Items), len(wanted))
	}
	full, err := inventory.OpenPVFEquipmentCatalog(a, index)
	if err != nil {
		t.Fatal(err)
	}
	defer full.Close()
	gear := inventory.EquipmentCatalog{Full: full}
	kinds := []string{"[weapon]", "[coat]", "[pants]", "[shoulder]", "[waist]", "[shoes]", "[amulet]", "[wrist]", "[ring]", "[support]", "[magic stone]", "[earring]"}
	failures := 0
	for _, item := range p.Equipment {
		if _, err := gear.Reward(item.ID); err != nil {
			t.Errorf("award %d: %v", item.ID, err)
			failures++
			continue
		}
		kind, err := gear.EquipmentKind(item.ID)
		if err != nil || kind != kinds[item.Kind] {
			t.Fatalf("kind %d: %s %v", item.ID, kind, err)
		}
		if _, err := gear.RewardType(item.ID); err != nil {
			t.Fatalf("record type %d: %v", item.ID, err)
		}
	}
	if failures > 0 {
		t.Fatalf("unusable candidates=%d", failures)
	}
	for _, d := range p.Dungeons {
		setIDs := map[uint32]bool{}
		for _, id := range d.Items {
			item := definitions[id]
			if item.Common || !item.Global {
				t.Fatal("invalid featured target", d.ID, id)
			}
			if item.Rarity != 3 && item.Rarity != 6 && item.Rarity != 4 {
				t.Fatal("hidden/global rarity advertised", d.ID, id)
			}
			if item.Set != 0 {
				setIDs[item.Set] = true
			}
		}
		if len(d.Items) < 20 || len(d.Items) > 100 || len(setIDs) < 3 || len(setIDs) > 10 {
			t.Fatalf("dungeon %d: sets=%d items=%d", d.ID, len(setIDs), len(d.Items))
		}
		for _, level := range []int{int(d.Base), 100} {
			for diff := byte(1); diff <= 5; diff++ {
				plan, err := makeWorldEquipmentPlan(p, d, level, diff)
				if err != nil {
					t.Fatal(err)
				}
				for rarity, pool := range plan.pools {
					if (rarity == 7 || rarity == 8) && len(plan.featured[rarity]) > 0 {
						t.Fatal("mythic/primeval has featured route", d.ID)
					}
					eligible := 0
					for _, item := range p.Equipment {
						if item.Global && item.Rarity == rarity && item.Level <= level {
							eligible++
						}
					}
					if len(pool) != eligible {
						t.Fatalf("dungeon %d global rarity %d: %d of %d", d.ID, rarity, len(pool), eligible)
					}
					for _, ticket := range pool {
						if !definitions[ticket.ID].Global {
							t.Fatal("invalid global target", ticket.ID)
						}
					}
					for _, ticket := range plan.featured[rarity] {
						if !p.Featured(d, ticket.ID) {
							t.Fatal("foreign target in featured pool", d.ID, ticket.ID)
						}
					}
				}
				out, err := plan.roll(d.ID*2654435761, 3, diff)
				if err != nil || len(out.Awards) != p.DifficultyRolls[diff-1] {
					t.Fatalf("dungeon %d level %d diff %d: %v", d.ID, level, diff, err)
				}
			}
		}
	}
	t.Logf("packed definitions=%d dungeons=%d regions=%d all award records valid", len(p.Equipment), len(p.Dungeons), len(p.Regions))
}
