package catalog

import (
	"dfolan/internal/catalog/pvf"
	"errors"
	"fmt"
)

const TitleVendingSelectionPath = "stackable/titlevending/title_selection.stk"

type TitleVendingReward struct {
	Template   uint32
	UpperBound int64
}

type TitleVendingPool struct {
	Coin    uint32
	Cost    uint32
	Rewards []TitleVendingReward
}

// ReadTitleVendingPool binds the original machine table to its local selection
// box. The presence of the local box opts this archive into the title machine.
func ReadTitleVendingPool(a pvf.Reader) (*TitleVendingPool, error) {
	box, err := ResolveScript(a, TitleVendingSelectionPath)
	if errors.Is(err, pvf.ErrFileNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	vm, err := ResolveScript(a, "etc/pcroom.vm")
	if err != nil {
		return nil, err
	}
	material := sectionCells(vm.Cells, "[material]")
	group := sectionCells(vm.Cells, "[group num]")
	output := sectionCells(vm.Cells, "[output]")
	if len(group) != 1 || group[0].Type != 0 || group[0].Value != 1 ||
		len(material) != 2 || material[0].Type != 0 || material[1].Type != 0 ||
		material[0].Value <= 0 || material[1].Value <= 0 || len(output) == 0 || len(output)%4 != 0 {
		return nil, fmt.Errorf("invalid title vending group, material or output")
	}
	pool := &TitleVendingPool{Coin: uint32(material[0].Value), Cost: uint32(material[1].Value)}
	categories, fixed := ParseSelectionCells(box.Cells)
	if fixed || len(categories) != 1 || categories[0].Category != [2]byte{0, 0} ||
		len(categories[0].Items) != len(output)/4 {
		return nil, fmt.Errorf("title vending selection list does not match the machine")
	}
	seen := map[uint32]bool{}
	var totalWeight int64
	for i, item := range categories[0].Items {
		row := output[4*i : 4*i+4]
		if row[0].Type != 0 || row[1].Type != 0 || row[2].Type != 0 || row[3].Type != 0 ||
			row[0].Value <= 0 || row[1].Value <= 0 || row[2].Value != 1 || row[3].Value != 0 ||
			uint32(row[0].Value) != item.Template || item.Count != 1 || seen[item.Template] {
			return nil, fmt.Errorf("invalid title vending reward row %d", i)
		}
		seen[item.Template] = true
		totalWeight += int64(row[1].Value)
		pool.Rewards = append(pool.Rewards, TitleVendingReward{Template: item.Template, UpperBound: totalWeight})
	}
	return pool, nil
}
