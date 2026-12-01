package gamedata

import (
	"dfolan/internal/catalog"
	"os"
	"testing"
)

func TestOdysseyCompletionNativeStartup(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("native read-only PVF required")
	}
	prior := catalog.OdysseySource
	defer catalog.SetOdysseySource(prior)
	c, err := PrepareCatalogs(CatalogInputs{
		Selection: "characters,odyssey-growth,odyssey-chapters", ArchivePath: path,
		IndexPath: "../../configs/items.index.json", ContentPolicyPath: "../../configs/pvf-mine-policy.json",
		CharacterPolicyPath: "../../configs/pvf-character-policy.json",
	}, CatalogAdapters{ValidatedSource: catalog.SetOdysseySource})
	if err != nil {
		t.Fatal(err)
	}
	if c.OdysseyCompletionRewards == nil || c.OdysseyGrowth.GraduateReward == 0 {
		t.Fatal("current native graduate or local honor mapping missing")
	}
	policy, err := catalog.LoadOdysseyCompletionRewards("../../configs/odyssey-completion-rewards.json")
	if err != nil {
		t.Fatal(err)
	}
	if c.OdysseyCompletionRewards.Honor != policy.Honor {
		t.Fatal("local honor override changed")
	}
	if err = c.OdysseyCompletionRewards.ValidateItems(*c.Items); err != nil {
		t.Fatal(err)
	}
	for _, ch := range c.OdysseyChapters.Chapters {
		r := c.OdysseyCompletionRewards.At(ch.Number)
		want := ch.Rewards
		if int(ch.Number) <= len(policy.Chapters) {
			want = policy.At(ch.Number)
		}
		if len(r) != len(want) {
			t.Fatal("chapter mapping mismatch", ch.Number)
		}
		for i, item := range r {
			if item != want[i] {
				t.Fatal("native reward/quantity mismatch", ch.Number, item, want[i])
			}
		}
	}
}
