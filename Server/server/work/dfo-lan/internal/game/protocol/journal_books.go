package protocol

// Journal/collection-book login and entry pushes recovered from the
// 20261006 official capture. Each encoder emits the exact wire shape for the
// local account's state; state fields the account does not have (journal
// entries, bookmarks, collected ids) stay empty rather than fabricated.

// CardBookInfo is NOTI529 CARD_BOOK_INFO: u32 count + count×u32 card ids the
// account registered. Empty collection -> bare count.
func CardBookInfo(ids []uint32) []byte {
	p := add32(nil, uint32(len(ids)))
	for _, id := range ids {
		p = add32(p, id)
	}
	return p
}

// StoryBookInfo is NOTI690 STORY_BOOK_INFO: u32 count + count records.
// No story records -> bare count.
func StoryBookInfo(records [][]byte) []byte {
	p := add32(nil, uint32(len(records)))
	for _, r := range records {
		p = append(p, r...)
	}
	return p
}

// EpicBookInfo is NOTI1140 EPIC_BOOK_INFO: u8 + u16 count + u16 + count rows
// of (u32 id + u32). Empty -> five header bytes.
func EpicBookInfo(rows [][2]uint32) []byte {
	p := add16([]byte{0}, uint16(len(rows)))
	p = add16(p, 0)
	for _, r := range rows {
		p = add32(p, r[0])
		p = add32(p, r[1])
	}
	return p
}

// AccountGuideQuestInspectList is the 12-byte S2C 2264
// ACCOUNT_GUIDE_QUEST_INSPECT_LIST push at entry. The captured account's
// inspect list is constant across every entry, so the same body is emitted.
func AccountGuideQuestInspectList() []byte {
	return []byte{1, 0, 0x2f, 0x52, 0, 0, 0x62, 0x0a, 0x2e, 0xbe, 0x3a, 0}
}

// EventGiftAvailability is the 8-byte S2C 2265
// EVENT_GIFT_USER_AVAILABILITY frame, constant in every captured push.
func EventGiftAvailability() []byte {
	return []byte{0, 0, 0xa5, 0x1f, 0x25, 0x7d, 0x3f, 0}
}

// titleBookPageTails are the constant 5-byte tags the official server puts at
// the end of each TITLE_BOOK_LIST page frame (u32 tag + u8), per page index
// 0..4, from the 20261006 capture.
var titleBookPageTails = [5][5]byte{
	{0x6f, 0x44, 0xc9, 0x0c, 0x43},
	{0xe8, 0x96, 0xf3, 0x70, 0x3e},
	{0x2b, 0x0b, 0xf8, 0x1a, 0x3f},
	{0x10, 0x94, 0x93, 0x75, 0x44},
	{0x07, 0x94, 0x16, 0xf5, 0x33},
}

// TitleBookPage is one NOTI344 TITLE_BOOK_LIST page frame: the page index
// sits in byte 3, then u32 + u8 u8 u8 + u32 tag + u8 tail. Captured empty
// pages are 16 bytes; a page with title rows carries a u32 row count and
// the rows after the second u32 — unimplemented rows are emitted in the
// empty shape.
func TitleBookPage(page uint32) []byte {
	p := append([]byte{0, 0, 0, byte(page)}, 0, 0, 0, 0, 0, 0, 0)
	if page < uint32(len(titleBookPageTails)) {
		t := titleBookPageTails[page]
		return append(p, t[0], t[1], t[2], t[3], t[4])
	}
	return append(p, make([]byte, 5)...)
}

// EquipmentSetJournalInfo is NOTI2610 EQUIPMENT_SET_JOURNAL_CHARAC_INFO: a
// fixed-capacity table of 2058 (u32 item id, u32 level) slots, packed in
// ascending id order, plus a u32 flag trailer. Journal entries the character
// never registered are absent from the packed prefix; the reader walks the
// fixed table so the full 16468 bytes are always sent.
func EquipmentSetJournalInfo(entries [][2]uint32, flag uint32) []byte {
	const slots = 2058
	if len(entries) > slots {
		entries = entries[:slots]
	}
	p := make([]byte, 0, slots*8+4)
	for i := 0; i < slots; i++ {
		if i < len(entries) {
			p = add32(p, entries[i][0])
			p = add32(p, entries[i][1])
		} else {
			p = add32(p, 0)
			p = add32(p, 0)
		}
	}
	return add32(p, flag)
}

// PrimerCollection is NOTI2842 PRIMER_COLLECTION. The DFO.exe reader
// (sub_140575920) unconditionally block-reads 104 bytes into the primer
// collection model, so the body must carry the full 104-byte record even
// when empty; the 32-byte official-CN shape belongs to a different client
// build and underflows this client into a deliberate fault. Empty account
// state = all-zero 104-byte record.
func PrimerCollection() []byte {
	return make([]byte, 104)
}

// NPCBookmarkInfo is NOTI1717 NPC_BOOKMARK_INFO: u32 count + u32 tag +
// u32 + u32. No bookmarks -> count 0 with the captured tag.
func NPCBookmarkInfo() []byte {
	p := add32(nil, 0)
	p = add32(p, 0x76a36be1)
	p = add32(p, 0x3f)
	return add32(p, 0)
}

// ItemDictionaryBookmarkList is NOTI2216 ITEM_DICTIONARY_BOOKMARK_LIST:
// u32 count + count×u32 bookmark ids + a four-u32 tail. No bookmarks ->
// count 0 with the captured tail tag.
func ItemDictionaryBookmarkList(ids []uint32) []byte {
	p := add32(nil, uint32(len(ids)))
	for _, id := range ids {
		p = add32(p, id)
	}
	p = add32(p, 0x7fc39a0c)
	p = add32(p, 0x44)
	p = add32(p, 0)
	return add32(p, 0)
}
