package protocol

import (
	"encoding/binary"
	"fmt"
)

const (
	CustomOptionFeedOpcode               uint16 = 2173
	CustomOptionExperienceTransferOpcode uint16 = 2013
	CustomOptionTransferOpcode           uint16 = 2014
)

var CustomOptionSoulTemplates = [...]uint32{10100115, 10100116, 10099773, 10099774, 10099775, 10158124, 10361516}

type CustomOptionSoulCost struct{ Template, Count uint32 }
type CustomOptionFeedRequest struct {
	Space    byte
	Slot     uint16
	Template uint32
	Targets  []CustomOptionSoulCost
}

// 14248DAC0 owns the 36B native layout: +13 space, +14 slot,
// +16 template, +20 four u32 quantities. The server also accepts a seven-entry
// vector for the seven authored soul qualities. No replacement UI is installed;
// this extension alone does not establish a native seven-slot selection page.
func DecodeCustomOptionFeed(p []byte) (CustomOptionFeedRequest, error) {
	var r CustomOptionFeedRequest
	if len(p) != 36 && len(p) != 48 {
		return r, fmt.Errorf("invalid custom growth material vector")
	}
	r.Space = p[13]
	r.Slot = binary.LittleEndian.Uint16(p[14:])
	r.Template = binary.LittleEndian.Uint32(p[16:])
	if (r.Space != 0 && r.Space != 3) || r.Slot == 0xffff || r.Template == 0 {
		return r, fmt.Errorf("invalid custom growth target")
	}
	for i := 0; i < (len(p)-20)/4; i++ {
		count := binary.LittleEndian.Uint32(p[20+i*4:])
		if count != 0 {
			r.Targets = append(r.Targets, CustomOptionSoulCost{CustomOptionSoulTemplates[i], count})
		}
	}
	if len(r.Targets) == 0 {
		return r, fmt.Errorf("no quality souls selected")
	}
	return r, nil
}

type CustomOptionTransferRequest struct {
	Space          byte
	Slot           uint16
	Template       uint32
	SourceSpace    byte
	SourceSlot     uint16
	SourceTemplate uint32
	ExchangeGrowth bool
	TargetOption   byte
	SourceOption   byte
	InheritCraft   bool
}

// 14248DC20: 2014 sends 38B for level transmission, 2013 sends
// 37B for equipment EXP transfer. Both decrypt to 40B after rounding.
func DecodeCustomOptionTransfer(opcode uint16, p []byte) (CustomOptionTransferRequest, error) {
	var r CustomOptionTransferRequest
	if len(p) != 40 {
		return r, fmt.Errorf("invalid custom growth transfer body")
	}
	r.Space = p[13]
	r.Slot = binary.LittleEndian.Uint16(p[14:])
	r.Template = binary.LittleEndian.Uint32(p[16:])
	switch opcode {
	case CustomOptionTransferOpcode:
		r.SourceSpace = 0
		r.TargetOption = p[20]
		r.SourceSlot = binary.LittleEndian.Uint16(p[21:])
		r.SourceTemplate = binary.LittleEndian.Uint32(p[23:])
		r.SourceOption = p[27]
		craft := binary.LittleEndian.Uint32(p[30:])
		if r.TargetOption >= 6 || r.SourceOption >= 6 || craft > 1 {
			return r, fmt.Errorf("invalid native option transmission selection")
		}
		r.InheritCraft = craft == 1
		if binary.LittleEndian.Uint32(p[34:]) != 0 {
			return r, fmt.Errorf("transfer tickets are not a growth material")
		}
	case CustomOptionExperienceTransferOpcode:
		if binary.LittleEndian.Uint32(p[29:]) != 0 {
			return r, fmt.Errorf("growth tickets are not a growth material")
		}
		r.SourceSpace = 0
		r.SourceSlot = binary.LittleEndian.Uint16(p[20:])
		r.SourceTemplate = binary.LittleEndian.Uint32(p[22:])
		if p[26] != 2 {
			return r, fmt.Errorf("invalid native EXP transfer mode")
		}
		r.ExchangeGrowth = true
	default:
		return r, fmt.Errorf("unknown custom growth transfer")
	}
	if (r.Space != 0 && r.Space != 3) || (r.SourceSpace != 0 && r.SourceSpace != 3) || r.Slot == 0xffff || r.SourceSlot == 0xffff || r.Template == 0 || r.SourceTemplate == 0 || (r.Space == r.SourceSpace && r.Slot == r.SourceSlot) {
		return r, fmt.Errorf("invalid custom growth transfer identities")
	}
	return r, nil
}

// Generic command status is consumed before the registered callback.
// 2173 then reads u32 animation tier + u8 great-success flag;
// 2013 reads one great-success byte, and 2014 has no success body.
func CustomOptionGrowthSuccess() []byte { return []byte{1, 1, 0, 0, 0, 0} }
func CustomOptionTransferSuccess(addExperience bool) []byte {
	if addExperience {
		return []byte{1, 0}
	}
	return []byte{1}
}
