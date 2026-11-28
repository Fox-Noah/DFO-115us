package catalog

import (
	"dfolan/internal/catalog/pvf"
	"reflect"
	"testing"
)

type inlineTextReader struct{ pvf.Reader }

func (inlineTextReader) LocalizedText(ref pvf.LocalizedRef) (string, bool, error) {
	return "当前源文案", ref.Table == 4 && ref.Key == "wording", nil
}

func TestHardcodeTextTagAcceptsInlinedWording(t *testing.T) {
	for _, value := range []pvf.Token{{Type: 6, Text: "当前源文案"}, {Type: 8, Reference: "<4::wording>"}} {
		got, err := hardcodeTextTagCells(inlineTextReader{}, []pvf.Token{{Type: 6, Text: maxLevelRewardTitleTag}, value}, maxLevelRewardTitleTag)
		if err != nil || got != "当前源文案" {
			t.Fatal(got, err)
		}
	}
	if _, err := hardcodeTextTagCells(inlineTextReader{}, []pvf.Token{{Type: 6, Text: maxLevelRewardTitleTag}, {Type: 6}}, maxLevelRewardTitleTag); err == nil {
		t.Fatal("empty mail wording accepted")
	}
}

func TestInlineRewardDeclarationsRetainSettlementIdentities(t *testing.T) {
	old := rewardDeclCells()
	inlined := append([]pvf.Token(nil), old...)
	values := map[string]string{"SetEquipmentReward": "套装装备", "SetOathPrimerReward": "套装誓约/星蕴石", "RareEquipmentReward": "通用星蕴石", "WeaponEquipmentReward": "普通/传世武器", "MonsterCard_ExpectationReward_0": "怪物卡片"}
	keys := map[string]string{}
	for key, text := range values {
		keys[text] = key
	}
	for i, c := range inlined {
		if c.Type == 8 {
			key := stringKey(c.Reference)
			inlined[i] = pvf.Token{Type: 6, Text: values[key]}
		}
	}
	got := rewardDeclarations(inlined)
	normalizeRewardNames(got, keys)
	if want := rewardDeclarations(old); !reflect.DeepEqual(got, want) {
		t.Fatalf("inline declarations changed settlement: got=%+v want=%+v", got, want)
	}
}

func TestChannelInfoInlineNamesArePresentationOnly(t *testing.T) {
	old := []pvf.Token{{Type: 3, Text: "[dungeon]"}, {Type: 6, Text: "[elven_guard]"}, {Type: 8, Reference: "<4::area>"}, {Type: 0, Value: 1}, {Type: 0, Value: 2}, {Type: 3, Text: "[/dungeon]"}, {Type: 3, Text: "[server]"}, {Type: 0, Value: 1}, {Type: 8, Reference: "<4::channel>"}, {Type: 0, Value: 6}, {Type: 0, Value: 3}, {Type: 6, Text: "[none]"}, {Type: 2, Number: 0.5}}
	inlined := append([]pvf.Token(nil), old...)
	for i, c := range inlined {
		if c.Type == 8 {
			inlined[i] = pvf.Token{Type: 6, Text: "带 空格的频道名"}
		}
	}
	if channelInfoStructuralText(old) != channelInfoStructuralText(inlined) {
		t.Fatal("inline names changed channel numeric projection")
	}
}
