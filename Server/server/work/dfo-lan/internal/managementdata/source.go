// Package managementdata prepares the same native catalogs used by the gateway
// for local administration commands. It has no storage or process side effects.
package managementdata

import (
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/gamedata"
	"dfolan/internal/inventory"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

// pvfChecksumSidecar remembers a verified full hash behind a cheap stat +
// head/tail fingerprint, so repeated GM starts do not SHA256 the 780MB archive.
type pvfChecksumSidecar struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	ModTimeNS int64  `json:"mod_time_ns"`
	QuickHash string `json:"quick_hash"`
	Checksum  string `json:"checksum"`
}

const pvfFingerprintWindow = 256 << 10

func (f Flags) checksumSidecarPath() string {
	return filepath.Join(f.ChecksumCacheDir, "pvf-checksum.json")
}

func (f Flags) currentChecksumStamp() (pvfChecksumSidecar, error) {
	var stamp pvfChecksumSidecar
	abs, err := filepath.Abs(f.ArchivePath)
	if err != nil {
		return stamp, err
	}
	file, err := os.Open(abs)
	if err != nil {
		return stamp, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return stamp, err
	}
	stamp.Path, stamp.Size, stamp.ModTimeNS = abs, info.Size(), info.ModTime().UnixNano()
	window := int64(pvfFingerprintWindow)
	if info.Size() < window*2 {
		window = info.Size() / 2
	}
	head := make([]byte, window)
	if window > 0 {
		if _, err := file.ReadAt(head, 0); err != nil {
			return stamp, err
		}
		tail := make([]byte, window)
		if _, err := file.ReadAt(tail, info.Size()-window); err != nil {
			return stamp, err
		}
		head = append(head, tail...)
	}
	sum := sha256.Sum256(head)
	stamp.QuickHash = fmt.Sprintf("%x", sum)
	return stamp, nil
}

func (f Flags) trustedPVFChecksum() (string, pvfChecksumSidecar) {
	var stamp pvfChecksumSidecar
	if f.Checksum != "" || f.ChecksumCacheDir == "" || f.ArchivePath == "" {
		return "", stamp
	}
	var err error
	stamp, err = f.currentChecksumStamp()
	if err != nil {
		return "", stamp
	}
	var saved pvfChecksumSidecar
	b, err := os.ReadFile(f.checksumSidecarPath())
	if err != nil || json.Unmarshal(b, &saved) != nil {
		return "", stamp
	}
	if saved.Path == stamp.Path && saved.Size == stamp.Size && saved.ModTimeNS == stamp.ModTimeNS &&
		saved.QuickHash == stamp.QuickHash && len(saved.Checksum) == 64 {
		return saved.Checksum, stamp
	}
	return "", stamp
}

func (f Flags) saveTrustedPVFChecksum(stamp pvfChecksumSidecar, checksum string) {
	if f.ChecksumCacheDir == "" || len(checksum) != 64 {
		return
	}
	stamp.Checksum = checksum
	b, err := json.Marshal(stamp)
	if err != nil {
		return
	}
	if err := os.MkdirAll(f.ChecksumCacheDir, 0o755); err != nil {
		return
	}
	tmp := f.checksumSidecarPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		_ = os.Rename(tmp, f.checksumSidecarPath())
	}
}

type Flags struct {
	Mode, ArchivePath, Checksum, DropPolicy, CharacterPolicy string
	CheckOnly                                                bool
	// ChecksumCacheDir holds the stat+fingerprint sidecar used to skip the
	// full 780MB SHA256 pass on every GM backend start.
	ChecksumCacheDir string
}

func Register(fs *flag.FlagSet) *Flags {
	f := new(Flags)
	fs.StringVar(&f.Mode, "catalog-source", "pvf", "static catalog source: pvf; legacy json is refused")
	fs.StringVar(&f.ArchivePath, "pvf-archive", "", "explicit inner PVF path")
	fs.StringVar(&f.Checksum, "pvf-source-checksum", "", "optional exact inner PVF SHA256; empty derives the verified resource hash")
	fs.StringVar(&f.DropPolicy, "pvf-drop-policy", "configs/pvf-drop-policy.json", "existing source-free drop/equipment selection policy")
	fs.StringVar(&f.CharacterPolicy, "pvf-character-policy", "configs/pvf-character-policy.json", "existing initial shortcut and command policy")
	fs.BoolVar(&f.CheckOnly, "check-catalogs", false, "prepare catalogs and exit before accessing storage; no character ID required")
	return f
}

// Open only prepares read-only native data. Explicit SHA256 is a resource
// assertion; an empty assertion uses the verified archive hash, never a save alias.
func (f Flags) Open() (*gamedata.Source, error) {
	if f.Mode != "pvf" {
		return nil, fmt.Errorf("management catalogs require catalog-source=pvf; JSON content is retired")
	}
	trusted, stamp := f.trustedPVFChecksum()
	if trusted != "" {
		log.Printf("PVF 校验和缓存命中，跳过全档哈希")
	}
	src, err := gamedata.Open(gamedata.Options{Mode: gamedata.PVF, ArchivePath: f.ArchivePath, ExpectedChecksum: f.Checksum, TrustedChecksum: trusted, DerivedCacheDir: f.ChecksumCacheDir})
	if err != nil {
		return nil, err
	}
	if trusted == "" {
		f.saveTrustedPVFChecksum(stamp, src.Snapshot().Checksum)
	}
	return src, nil
}

func ReadPolicy(path string, out any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("policy %s has trailing data", path)
	}
	return nil
}

func Characters(s *gamedata.Source, policyPath string) (catalog.Characters, error) {
	var policy catalog.CharacterRuntimePolicy
	if err := ReadPolicy(policyPath, &policy); err != nil {
		return catalog.Characters{}, err
	}
	raw, err := s.Characters("")
	if err != nil {
		return raw, err
	}
	out, err := catalog.ProjectCharacterRuntime(raw, policy)
	s.ReleaseReadCaches()
	return out, err
}

// Equipment retains the gateway's base/quest selection and attaches the same
// full native LIST resolver for grant templates outside that selection.
func Equipment(s *gamedata.Source, index catalog.ItemIndex, policy inventory.DropPolicy) (*inventory.EquipmentCatalog, error) {
	quests, err := s.Quests("")
	if err != nil {
		return nil, err
	}
	gear, err := s.EquipmentSelection(index, quests, policy)
	if err != nil {
		return nil, err
	}
	gear.Full, err = s.Equipment(index)
	s.ReleaseReadCaches()
	return gear, err
}

func Awarder(s *gamedata.Source, dropPolicyPath, bagRulesPath string) (*inventory.Awarder, error) {
	index, err := s.ItemIndex("")
	if err != nil {
		return nil, err
	}
	s.ReleaseReadCaches()
	return AwarderWithIndex(s, index, dropPolicyPath, bagRulesPath)
}

// AwarderWithIndex 复用已经按 PVF 快照构建/载入的原生物品索引。
// Awarder 会在内部重复构建一次同一个索引；调用方持有索引时走这里。
func AwarderWithIndex(s *gamedata.Source, index catalog.ItemIndex, dropPolicyPath, bagRulesPath string) (*inventory.Awarder, error) {
	policy, err := inventory.ReadDropPolicy(dropPolicyPath)
	if err != nil {
		return nil, err
	}
	loot, err := s.Loot(policy.MaximumLootGrade)
	if err != nil {
		return nil, err
	}
	for _, id := range policy.ExcludedLootIDs {
		delete(loot.Items, id)
	}
	if err := loot.SupplementItemIndex(index); err != nil {
		return nil, err
	}
	s.ReleaseReadCaches()
	gear, err := Equipment(s, index, policy)
	if err != nil {
		return nil, err
	}
	rules, err := inventory.LoadBagRules(bagRulesPath, s.Snapshot().Checksum)
	if err != nil {
		gear.Full.Close()
		return nil, err
	}
	return &inventory.Awarder{Catalog: loot, Rules: rules, Equipment: gear}, nil
}

func Report(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}
