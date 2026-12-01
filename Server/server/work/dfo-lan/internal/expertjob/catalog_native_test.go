package expertjob

import (
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"os"
	"testing"
)

// Native catalog tests read the live inner PVF, following the same
// DFO_PVF_CORE_TEST_ARCHIVE convention as the other native-source tests.
func loadNativeTestCatalog(t *testing.T) *Catalog {
	t.Helper()
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for native expert-job sources")
	}
	a, err := pvf.OpenReadOnly(pvf.Options{Path: path, MaxBytes: 1024 * 1024 * 1024}, os.Getenv("DFO_PVF_CORE_TEST_KEY"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer a.Close()
	index, err := catalog.ImportItemIndex(a)
	if err != nil {
		t.Fatalf("item index: %v", err)
	}
	c, err := NativeCatalog(a, index)
	if err != nil {
		t.Fatalf("native catalog: %v", err)
	}
	return c
}

func TestNativeCatalog_EnchanterShape(t *testing.T) {
	c := loadNativeTestCatalog(t)
	if c.Skill != 191 {
		t.Fatalf("enchanter skill %d", c.Skill)
	}
	if c.EnduranceInitial != 300 || c.EnduranceReduce != [2]uint32{1, 3} {
		t.Fatalf("endurance %d/%v", c.EnduranceInitial, c.EnduranceReduce)
	}
	if len(c.Recipes) != 6 {
		t.Fatalf("recipes %d", len(c.Recipes))
	}
	if len(c.Cards) != 798 {
		t.Fatalf("cards %d", len(c.Cards))
	}
	if len(c.ExpertnessExp) == 0 {
		t.Fatal("expertness thresholds empty")
	}
}

func TestNativeRecipeSection_CommonScroll(t *testing.T) {
	c := loadNativeTestCatalog(t)
	recipe, section, ok := c.RecipeSection(10015129)
	if !ok {
		t.Fatal("common scroll recipe missing")
	}
	if recipe.IntData != 2 || recipe.ExpertJobLevel != 1 {
		t.Fatalf("recipe %+v", recipe)
	}
	if len(section.Cards) == 0 {
		t.Fatal("common section whitelist empty")
	}
	if len(recipe.Inputs) == 0 {
		t.Fatal("recipe inputs empty")
	}
}

func TestNativeCatalog_CardParts(t *testing.T) {
	c := loadNativeTestCatalog(t)
	card, ok := c.Cards[3619]
	if !ok {
		t.Fatal("observed card 3619 missing")
	}
	if len(card.Parts) == 0 {
		t.Fatal("card parts empty")
	}
}
