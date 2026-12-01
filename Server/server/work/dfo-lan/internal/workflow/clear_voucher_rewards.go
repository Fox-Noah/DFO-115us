package workflow

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/database"
	"dfolan/internal/loot"
	"encoding/json"
	"fmt"
)

func clearRunVoucher(cat catalog.LootCatalog, role database.Character, run string) (loot.Award, error) {
	service := &loot.Service{Catalog: cat}
	return service.ClearVoucher(LootRole(role), run)
}

// FreezeFixed retains the authored Forest rows and resolved equipment roll in
// the same durable plan used by source-driven legion settlements.
func (s *LegionRewardService) FreezeFixed(ctx context.Context, role database.Character, content string, dungeon uint32, run string, basic, additional []loot.Award) (database.Character, LegionRewardPlan, error) {
	var empty LegionRewardPlan
	if s == nil || s.Store == nil || s.Awarder == nil || run == "" || content == "" || dungeon == 0 || role.ID <= 0 || role.AccountID <= 0 {
		return role, empty, fmt.Errorf("fixed legion reward owner/run missing")
	}
	saved, frozen, err := commitEquipmentEvent(ctx, s.Store, role, "legion-phase-freeze:"+run, "legion-phase-source-v1", func(current database.Character) (json.RawMessage, LegionRewardPlan, error) {
		state, progress, err := readLegionRewards(current.State)
		if err != nil {
			return nil, empty, err
		}
		plan := LegionRewardPlan{Run: run, Source: current.ConfigVersion, ContentChecksum: s.Awarder.Catalog.Source.Checksum, Content: content, Dungeon: dungeon, Eligible: true, Basic: append([]loot.Award(nil), basic...), Additional: append([]loot.Award(nil), additional...)}
		voucher, err := clearRunVoucher(s.Awarder.Catalog, current, run)
		if err != nil {
			return nil, empty, err
		}
		if voucher.Amount != 0 {
			plan.Basic = append(plan.Basic, voucher)
		}
		if len(plan.Basic) > 35 || len(plan.Additional) > 15 {
			return nil, empty, fmt.Errorf("fixed legion rewards exceed native display capacity")
		}
		for _, item := range append(append([]loot.Award(nil), plan.Basic...), plan.Additional...) {
			if item.Template == 0 || item.Amount == 0 {
				return nil, empty, fmt.Errorf("invalid fixed legion product")
			}
		}
		progress.Pending[run] = plan
		next, err := saveLegionRewards(state, progress)
		return next, plan, err
	})
	if err == nil && (frozen.Run != run || frozen.Content != content || frozen.Dungeon != dungeon) {
		err = fmt.Errorf("fixed legion receipt belongs to another source phase")
	}
	return saved, frozen, err
}
