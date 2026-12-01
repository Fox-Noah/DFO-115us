package catalog

import (
	"crypto/sha256"
	"dfolan/internal/catalog/pvf"
	"fmt"
)

// MonsterCollectionSourcePath is the native directory of the monster
// collection tables inside the live inner PVF. The five .cos tables are the
// single content source for CMD2023/2024 and the NOTI2200/2201/2202/2204
// frames - there is no JSON runtime fallback.
const MonsterCollectionSourcePath = "contents/2022/110levelextensionsystem/monstercollection"

// NativeMonsterCollection reads the five collection tables straight from the
// archive and validates them through the same invariant checks the
// historical JSON baseline used. A missing file or malformed table is an
// explicit error.
func NativeMonsterCollection(a pvf.Reader) (*MonsterCollection, error) {
	read := func(name string) (string, error) {
		f, ok := a.FindFile(MonsterCollectionSourcePath + "/" + name)
		if !ok {
			return "", fmt.Errorf("missing native monster collection table %s/%s", MonsterCollectionSourcePath, name)
		}
		text, err := a.FileText(f.Index)
		if err != nil {
			return "", fmt.Errorf("read %s/%s: %w", MonsterCollectionSourcePath, name, err)
		}
		return text, nil
	}
	var c MonsterCollection
	var digest []byte
	mix := func(name, text string) {
		h := sha256.Sum256([]byte(name + "\x00" + text))
		nd := make([]byte, 0, len(digest)+len(h))
		nd = append(nd, digest...)
		nd = append(nd, h[:]...)
		digest = nd
	}
	monsterText, err := read("monster.cos")
	if err != nil {
		return nil, err
	}
	mix("monster.cos", monsterText)
	if c.Collections, err = ImportMonsterCollections(monsterText); err != nil {
		return nil, fmt.Errorf("monster.cos: %w", err)
	}
	piecesText, err := read("pieces.cos")
	if err != nil {
		return nil, err
	}
	mix("pieces.cos", piecesText)
	if c.Pieces, err = ImportMonsterCollectionPieces(piecesText); err != nil {
		return nil, fmt.Errorf("pieces.cos: %w", err)
	}
	groupText, err := read("group.cos")
	if err != nil {
		return nil, err
	}
	mix("group.cos", groupText)
	if c.Groups, err = ImportMonsterCollectionGroups(groupText); err != nil {
		return nil, fmt.Errorf("group.cos: %w", err)
	}
	rewardsText, err := read("rewards.cos")
	if err != nil {
		return nil, err
	}
	mix("rewards.cos", rewardsText)
	if c.Rewards, err = ImportMonsterCollectionRewards(rewardsText); err != nil {
		return nil, fmt.Errorf("rewards.cos: %w", err)
	}
	c.Drops = map[uint32][]MonsterCollectionDropRow{}
	if dropsText, derr := read("drops.cos"); derr == nil {
		mix("drops.cos", dropsText)
		if c.Drops, err = ImportMonsterCollectionDrops(dropsText); err != nil {
			return nil, fmt.Errorf("drops.cos: %w", err)
		}
	}
	c.Model = MonsterCollectionModel
	c.Source = a.Snapshot()
	c.DefinitionPath = MonsterCollectionSourcePath
	h := sha256.Sum256(digest)
	c.DefinitionSHA = fmt.Sprintf("%x", h)
	if len(c.Collections) == 0 || len(c.Pieces) == 0 {
		return nil, fmt.Errorf("empty monster collection catalog")
	}
	return validateMonsterCollection(&c)
}
