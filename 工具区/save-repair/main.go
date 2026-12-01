// The GUI staging worker. This file is injected by build.py only; it is not
// part of the normal gateway build and never calls its bootstrap or listeners.
package main

import (
	"bytes"
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/gamedata"
	"dfolan/internal/inventory"
	"dfolan/internal/savecontract"
	"dfolan/internal/workflow"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

type repairStep struct {
	name string
	run  func(database.Character) (database.Character, bool, error)
}

type repairIssue struct {
	Character int64  `json:"character_id"`
	Step      string `json:"step"`
	Reason    string `json:"reason"`
}
type repairReport struct {
	Status                string            `json:"status"`
	Visited               int               `json:"visited"`
	Applied               map[string]int    `json:"applied"`
	Pending               []repairIssue     `json:"pending"`
	RuleChecksum          string            `json:"rule_checksum"`
	FemaleMechanicUnspent map[int64][2]*int `json:"female_mechanic_unspent,omitempty"`
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--metadata" {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"format": "115us-offline-save-repair-v1", "save_identity": savecontract.Identity()})
		return
	}
	fs := flag.NewFlagSet("save-repair", flag.ContinueOnError)
	root := fs.String("root", "", "client root")
	apply := fs.Bool("apply", false, "GUI staging worker")
	check := fs.Bool("check-source", false, "read-only source preparation")
	stage := fs.String("stage", "", "owned staging database")
	reference := fs.String("reference", "", "reference request JSON")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	absolute, err := filepath.Abs(*root)
	if err == nil && !*check && *reference == "" && (!*apply || os.Getenv("DFO_SAVE_REPAIR_ROOT") != absolute) {
		err = errors.New("run the save-upgrade GUI with the game closed")
	}
	if err == nil {
		err = runOfflineRepair(absolute, *check, *stage, *reference)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func readRepairJSON(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(bytes.TrimPrefix(raw, []byte{239, 187, 191}), target)
}

func runOfflineRepair(root string, check bool, stage, reference string) error {
	if _, err := os.Stat(filepath.Join(root, "DFO.exe")); err != nil {
		return err
	}
	module := filepath.Join(root, "Server", "server", "work", "dfo-lan")
	archive := filepath.Join(root, "Script.pvf")
	var profile struct {
		Environment map[string]string `json:"environment"`
	}
	if readRepairJSON(filepath.Join(module, "configs", "pvf-default.json"), &profile) == nil {
		if configured := profile.Environment["DFO_PVF_ARCHIVE"]; configured != "" && configured != "client:Script.pvf" {
			archive = configured
			if !filepath.IsAbs(archive) {
				archive = filepath.Join(module, archive)
			}
		}
	}
	source, err := gamedata.Open(gamedata.Options{Mode: gamedata.PVF, ArchivePath: archive, DerivedCacheDir: "-"})
	if err != nil {
		return err
	}
	defer source.Close()
	fmt.Fprintln(os.Stderr, "Reading current item and skill rules...")
	unavailable := map[string]bool{}
	preparationIssues := []repairIssue{}
	noteUnavailable := func(name string, err error, steps ...string) {
		if err == nil {
			return
		}
		preparationIssues = append(preparationIssues, repairIssue{0, name, err.Error()})
		for _, step := range steps {
			unavailable[step] = true
		}
	}
	jobs, err := source.Characters("")
	noteUnavailable("character-rules", err, "skill-policy", "technique-points", "clone-avatars")
	if reference != "" {
		var request referenceRequest
		if err = readRepairJSON(reference, &request); err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(prepareSaveReference(jobs, request, source.Snapshot().Checksum))
	}
	index, err := source.ItemIndex("")
	if err != nil {
		return err
	}
	full, err := source.Equipment(index)
	if err != nil {
		return err
	}
	gear := &inventory.EquipmentCatalog{Source: index.Source, Full: full}
	learning, err := source.Learning(jobs)
	noteUnavailable("learning-rules", err, "skill-policy")
	loot := catalog.LootCatalog{Source: index.Source, Items: map[uint32]catalog.LootItem{}}
	if err = loot.SupplementItemIndex(index); err != nil {
		return err
	}
	bagRules, err := inventory.LoadBagRules(filepath.Join(module, "configs", "inventory.current37.json"), index.Source.Checksum)
	noteUnavailable("bag-rules", err, "stack-placement", "pet-consumables", "clone-avatars", "avatar-instances", "box-rewards", "shared-materials")
	wearRules, err := inventory.LoadWearRules(filepath.Join(module, "configs", "equipment-wear.current35.json"), index.Source.Checksum)
	noteUnavailable("wear-rules", err, "worn-identity", "clone-avatars", "avatar-instances")
	emblems, err := source.EmblemInlay(index)
	noteUnavailable("emblem-rules", err, "avatar-instances")
	recast, err := source.AvatarRecast(index)
	noteUnavailable("avatar-recast-rules", err, "clone-avatars", "avatar-instances")
	var boxPolicy inventory.BoxSourcePolicy
	var boxes *inventory.BoxCatalog
	err = readRepairJSON(filepath.Join(module, "configs", "pvf-box-policy.json"), &boxPolicy)
	if err == nil {
		boxes, err = source.Boxes(index, boxPolicy)
	}
	noteUnavailable("box-rules", err, "box-rewards")
	err = inventory.InitOfflineCustomOptions(gear)
	noteUnavailable("custom-options-rules", err, "custom-options")
	towns, townErr := source.OfflineChannelTowns()
	noteUnavailable("channel-rules", townErr, "world-position")
	if check {
		count := 0
		if boxes != nil {
			count = boxes.TableCount()
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"status": "source-checked", "save_identity": savecontract.Identity(), "items": len(loot.Items), "boxes": count, "pending": preparationIssues})
	}
	config, err := database.LoadConfig(filepath.Join(module, "runtime", "storage", "local.json"))
	if err != nil {
		return err
	}
	if config.SQLitePath == "" {
		return errors.New("no existing SQLite save")
	}
	if info, err := os.Stat(config.SQLitePath); err != nil || info.IsDir() {
		return errors.New("no existing SQLite save; nothing created")
	}
	stage, err = filepath.Abs(stage)
	if err != nil {
		return err
	}
	stagingRoot := filepath.Join(root, "存档备份", ".work")
	canonicalStage, e := filepath.EvalSymlinks(stage)
	if e != nil {
		return e
	}
	canonicalRoot, e := filepath.EvalSymlinks(stagingRoot)
	if e != nil {
		return e
	}
	rel, e := filepath.Rel(canonicalRoot, canonicalStage)
	if e != nil || rel == "." || strings.HasPrefix(rel, "..") || strings.EqualFold(canonicalStage, config.SQLitePath) || os.Getenv("DFO_SAVE_REPAIR_STAGE") != canonicalStage {
		return errors.New("only an owned staging database may be written")
	}
	lease, err := os.ReadFile(canonicalStage + ".admin-guard")
	if err != nil || string(lease) != os.Getenv("DFO_SAVE_REPAIR_PARENT") || len(lease) == 0 {
		return errors.New("missing parent stage lease")
	}
	config.SQLitePath = canonicalStage
	ctx := context.Background()
	store, err := database.OpenUpgradeStage(ctx, config)
	if err != nil {
		return err
	}
	defer store.Close()
	items := &inventory.ItemService{Model: "offline-save-repair-v1", Catalog: loot, BagRules: bagRules, Equipment: gear, EmblemInlay: emblems, Boxes: boxes, WearRules: wearRules}
	wear := &workflow.WearService{Store: store, WearService: inventory.WearService{Catalog: gear, Professions: jobs, BagRules: bagRules, Rules: wearRules, AvatarRecast: recast, AvatarRecastLoot: &loot}}
	characters := &character.Service{Store: store, Catalog: jobs, Learning: learning, Equipment: gear, WearRules: wearRules}
	client := &gameConnection{gatewayRuntime: &gatewayRuntime{gameStore: store, itemService: items, wearService: wear}, characters: characters}
	avatar := client.avatarStandardService()
	report := repairReport{Status: "applied", Applied: map[string]int{}, Pending: preparationIssues, RuleChecksum: source.Snapshot().Checksum}
	scrubbed := int64(0)
	var scrubErr error
	if !unavailable["world-position"] {
		scrubbed, scrubErr = store.ScrubPollutedWorldPositions(ctx, towns)
	}
	e = scrubErr
	if e != nil {
		report.Pending = append(report.Pending, repairIssue{0, "world-position", e.Error()})
	}
	if scrubbed > 0 {
		report.Applied["world-position"] = int(scrubbed)
	}
	ids, err := store.OfflineCharacterIDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		role, e := store.AdminCharacter(ctx, id)
		if e != nil {
			report.Pending = append(report.Pending, repairIssue{id, "read-character", e.Error()})
			continue
		}
		report.Visited++
		otherSteps := []repairStep{
			{"skill-policy", func(r database.Character) (database.Character, bool, error) {
				return characters.ReconcileTalentSkills(ctx, r)
			}},
			{"technique-points", func(r database.Character) (database.Character, bool, error) {
				return characters.ReconcileTechniquePoints(ctx, r)
			}},
			{"custom-options", func(r database.Character) (database.Character, bool, error) {
				return workflow.RepairOfflineCustomOptions(ctx, store, r)
			}},
			{"avatar-instances", func(r database.Character) (database.Character, bool, error) { return avatar.Reconcile(ctx, r) }},
			{"box-rewards", func(r database.Character) (database.Character, bool, error) {
				return (&workflow.ItemService{Store: store, Items: items}).RepairBoxRewards(ctx, r)
			}},
			{"shared-materials", func(r database.Character) (database.Character, bool, error) {
				return repairOfflineAccountMaterials(ctx, store, r)
			}},
		}
		var steps []repairStep
		for _, scope := range []string{"material-aliases", "worn-identity", "clone-avatars", "stack-placement", "pet-consumables", "pet-equipment", "pet-creatures"} {
			steps = append(steps, repairStep{scope, func(r database.Character) (database.Character, bool, error) {
				return repairOfflineInventoryStep(ctx, store, r, wear, items, scope)
			}})
		}
		steps = append(steps, otherSteps...)
		for _, step := range steps {
			if unavailable[step.name] {
				continue
			}
			next, changed, e := invokeRepair(role, step.run)
			if e != nil {
				report.Pending = append(report.Pending, repairIssue{role.ID, step.name, e.Error()})
				// Independent updates still run on this character's latest state.
				if current, readErr := store.AdminCharacter(ctx, role.ID); readErr == nil {
					role = current
				}
				continue
			}
			role = next
			if changed {
				report.Applied[step.name]++
			}
		}
		if role.Profession == 5 {
			if unspent := characters.FemaleMechanicUnspent(role); unspent != [2]*int{} {
				if report.FemaleMechanicUnspent == nil {
					report.FemaleMechanicUnspent = make(map[int64][2]*int)
				}
				report.FemaleMechanicUnspent[id] = unspent
			}
		}
		if status, e := workflow.ReadAvatarStandardState(role.State); e == nil && len(status.Pending) > 0 {
			report.Pending = append(report.Pending, repairIssue{role.ID, "avatar-emblem-refunds", "bag full; pending refund remains owned"})
		}
	}
	if len(report.Pending) > 0 {
		report.Status = "partial"
	}
	return json.NewEncoder(os.Stdout).Encode(report)
}

func repairOfflineAccountMaterials(ctx context.Context, store *database.Store, role database.Character) (database.Character, bool, error) {
	unchanged := errors.New("no offline account material changes")
	saved, _, err := store.CommitAccountMaterialSweep(ctx, role.AccountID, role.ID, role.ConfigVersion,
		func(current database.Character, counts json.RawMessage) (json.RawMessage, json.RawMessage, error) {
			state, updated, err := inventory.MigrateAccountMaterialState(current.State, counts)
			if err != nil || !bytes.Equal(state, current.State) {
				return state, updated, err
			}
			var before, after inventory.AccountMaterials
			if err := json.Unmarshal(counts, &before); err != nil {
				return nil, nil, err
			}
			if err := json.Unmarshal(updated, &after); err != nil {
				return nil, nil, err
			}
			if before.Version == after.Version && maps.Equal(before.Counts, after.Counts) {
				// The existing transaction rolls back, including any empty storage row it initialized.
				return nil, nil, unchanged
			}
			return state, updated, nil
		})
	if errors.Is(err, unchanged) {
		return role, false, nil
	}
	return saved, err == nil, err
}

func repairOfflineInventory(ctx context.Context, store *database.Store, role database.Character, wear *workflow.WearService, items *inventory.ItemService) (database.Character, bool, error) {
	return repairOfflineInventoryStep(ctx, store, role, wear, items, "all")
}

func invokeRepair(role database.Character, run func(database.Character) (database.Character, bool, error)) (next database.Character, changed bool, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			next, changed, err = role, false, fmt.Errorf("update left unchanged: %v", failure)
		}
	}()
	return run(role)
}

func repairOfflineInventoryStep(ctx context.Context, store *database.Store, role database.Character, wear *workflow.WearService, items *inventory.ItemService, scope string) (database.Character, bool, error) {
	next, changed, err := inventory.PrepareOfflineInventoryStep(role.State, &wear.WearService, items, scope)
	if err != nil || !changed {
		return role, false, err
	}
	// This is a pure correction of current state, not a reward transaction.
	// An old repair receipt must not suppress a newly restored old state.
	saved, err := store.SaveCharacterState(ctx, role.AccountID, role.ID, role.ConfigVersion, func(current database.Character) (json.RawMessage, error) {
		if !bytes.Equal(current.State, role.State) {
			return nil, errors.New("save changed during repair; retry after closing the game")
		}
		return next, nil
	})
	saved.WireID = role.WireID
	return saved, err == nil, err
}
