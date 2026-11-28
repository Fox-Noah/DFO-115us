package catalog

import "fmt"

// ClearVoucherChoice is authored in the same PVF table as clear-card rewards.
// Weight is relative; each completed run receives exactly one selected item.
type ClearVoucherChoice struct{ Template, Weight uint32 }

func ClearVoucherChoices(s ScriptRecord) ([]ClearVoucherChoice, error) {
	var rows []ClearVoucherChoice
	cells := sectionCells(s.Cells, "[local clear voucher rewards]")
	if len(cells)%2 != 0 {
		return nil, fmt.Errorf("%s: unpaired clear voucher rewards", s.Path)
	}
	seen := map[uint32]bool{}
	for i := 0; i < len(cells); i += 2 {
		id, weight := cells[i], cells[i+1]
		if id.Type != 0 || weight.Type != 0 || id.Value <= 0 || weight.Value <= 0 || seen[uint32(id.Value)] {
			return nil, fmt.Errorf("%s: invalid clear voucher reward", s.Path)
		}
		seen[uint32(id.Value)] = true
		rows = append(rows, ClearVoucherChoice{uint32(id.Value), uint32(weight.Value)})
	}
	return rows, nil
}

// CeraVoucherAmount reads the exchange value from the owned item's PVF script.
// Ordinary consumables have no such section and retain their existing path.
func CeraVoucherAmount(s ScriptRecord) (uint32, bool, error) {
	cells := sectionCells(s.Cells, "[local cera voucher]")
	if len(cells) == 0 {
		return 0, false, nil
	}
	if len(cells) != 1 || cells[0].Type != 0 || cells[0].Value <= 0 {
		return 0, true, fmt.Errorf("%s: invalid Cera voucher amount", s.Path)
	}
	return uint32(cells[0].Value), true, nil
}

// AutomaticClearVoucherAmount is limited to the four authored local vouchers.
// These IDs identify the supported domain; amounts and draw weights stay in
// PVF. A later draw-table edit must not change delivery of an already frozen
// voucher. The native flag does not enable arbitrary automatic consumables.
func AutomaticClearVoucherAmount(c LootCatalog, template uint32) (uint32, bool, error) {
	switch template {
	case 199991050, 199991100, 199991500, 199992000:
	default:
		return 0, false, nil
	}
	if c.Items[template].Kind != "stackable" {
		return 0, false, fmt.Errorf("clear voucher %d is not stackable", template)
	}
	script, err := c.ItemScript(template)
	if err != nil {
		return 0, false, err
	}
	auto := false
	for _, token := range script.Cells {
		if token.Type == 3 && token.Text == "[auto use on drop]" {
			auto = true
			break
		}
	}
	if !auto {
		return 0, false, nil
	}
	amount, voucher, err := CeraVoucherAmount(script)
	if err == nil && !voucher {
		err = fmt.Errorf("automatic clear voucher %d has no Cera value", template)
	}
	return amount, voucher, err
}
