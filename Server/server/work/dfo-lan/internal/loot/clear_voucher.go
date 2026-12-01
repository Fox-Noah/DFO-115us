package loot

import (
	"crypto/sha256"
	"dfolan/internal/catalog"
	"encoding/binary"
	"fmt"
)

// ClearVoucher selects the single extra card-list reward for an owned run.
// The draw is stable before/after reconnect; the existing frozen plan and
// per-run claim transaction own actual delivery, including paid-card retries.
func (s *Service) ClearVoucher(role Role, run string) (Award, error) {
	if s == nil || run == "" {
		return Award{}, fmt.Errorf("clear voucher owner/run mismatch")
	}
	rows, err := catalog.ClearVoucherChoices(s.Catalog.Rules["etc/itemdropinfo_clearreward.etc"])
	if err != nil || len(rows) == 0 {
		return Award{}, err
	}
	var total uint64
	for _, row := range rows {
		total += uint64(row.Weight)
	}
	seed := sha256.Sum256([]byte(fmt.Sprintf("clear-voucher/%s/%s/%d/%d", role.ConfigVersion, run, role.AccountID, role.ID)))
	draw := binary.LittleEndian.Uint64(seed[:8]) % total
	for _, row := range rows {
		if draw < uint64(row.Weight) {
			if s.Catalog.Items[row.Template].Kind != "stackable" {
				return Award{}, fmt.Errorf("clear voucher %d is not a stackable item", row.Template)
			}
			script, err := s.Catalog.ItemScript(row.Template)
			if err != nil {
				return Award{}, err
			}
			if _, ok, err := catalog.CeraVoucherAmount(script); err != nil || !ok {
				if err == nil {
					err = fmt.Errorf("clear reward %d is not a Cera voucher", row.Template)
				}
				return Award{}, err
			}
			return Award{Template: row.Template, Amount: 1}, nil
		}
		draw -= uint64(row.Weight)
	}
	return Award{}, fmt.Errorf("clear voucher weights empty")
}

func (s *Service) appendMoonVoucher(role Role, p *MoonRewardPlan) error {
	voucher, err := s.ClearVoucher(role, p.Run)
	if err != nil || voucher.Amount == 0 {
		return err
	}
	if len(p.Grants) >= MoonRewardMaxRows {
		return fmt.Errorf("clear reward list has no room for voucher")
	}
	// Keep the regular item identity for the native card icon. The owning
	// claim transaction handles the voucher's automatic Cera effect; this row
	// remains separate from Moon's equipment/material pools.
	p.Grants = append(p.Grants, MoonRewardGrant{Template: voucher.Template, Count: voucher.Amount})
	return nil
}
