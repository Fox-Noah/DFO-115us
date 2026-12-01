package inventory

func PrepareCustomBag(b Bag) (Bag, error) {
	if customEquipmentSource == nil {
		return b, nil
	}
	var err error
	apply := func(rows []BagEquipment) ([]BagEquipment, error) {
		out := append([]BagEquipment(nil), rows...)
		for i := range out {
			out[i], err = PrepareCustomEquipment(out[i], b.customOwner)
			if err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	if b.Equipment, err = apply(b.Equipment); err != nil {
		return b, err
	}
	if b.Worn, err = apply(b.Worn); err != nil {
		return b, err
	}
	if b.Special != nil {
		out := make(map[byte][]BagEquipment, len(b.Special))
		for space, rows := range b.Special {
			if out[space], err = apply(rows); err != nil {
				return b, err
			}
		}
		b.Special = out
	}
	return b, nil
}
