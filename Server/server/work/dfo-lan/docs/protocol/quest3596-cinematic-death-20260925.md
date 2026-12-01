# Quest 3596 cinematic boss death — attempt 1/3

## Live evidence

- Player report: entering the Arden City boss room plays a cinematic; after it ends the boss dies and the dungeon settles, but the hunt objective stays at 0/1.
- Session `roles_persist_select_actor_town_world_live_detail_dungeon_manual_20260925_212422_220092_next37`, character 11: at `13:26:31.604Z` dungeon 93, quest maze 3 enters map 76086 with one monster.
- At `13:27:19.771Z`, after the story pause ends, CMD 39 reports entity `0x1033` dead with killer `0xFFFF`. The server confirms that death. The client immediately sends CMD 117 for the same entity.
- At `13:27:19.775Z`, the server sends NOTI 291 with quest 3596 (`0x0e0c`) still at progress 1, then NOTI 115 and NOTI 31 to enable settlement. This directly explains the failed objective.
- Current quest source: 3596 is a single-target `[hunt enemy]` objective for dungeon 93, monster 75043. Dungeon 93 maze 3 ends at map 76086; the map contains one rank-3 team-100 monster of template 75043.

## Confirmed baseline and generic follow-up — attempt 2/3

The player manually verified the first candidate: quest 3596 completes after the cinematic death. That establishes this route as the live confirmed baseline; separate submission evidence was not supplied.

The player then requested the same rule for every supported single-target hunt, without a quest-ID exception. Both `[hunt enemy]` and `[hunt monster]` now count any server-confirmed death of their configured target in the accepted quest's dedicated dungeon and maze, including killer `0xFFFF`. The server still requires a loaded run, a matching source entity/template, and an accepted quest before its model/source-checked storage update. `0xFFFF` remains unowned for drops and experience, and foreign explicit killers remain rejected by dungeon death confirmation. Duplicate deaths do not advance twice.

The generic follow-up reuses the existing NOTI 291 synchronization and needs no schema, packet-layout, or client patch change. Unit tests cover scripted target deaths for both hunt models and rejection of unconfirmed, wrong-route, wrong-entity, and wrong-template deaths. The generic rule is code-tested; only quest 3596 has been manually replayed so far.

Full `go test ./...` and `go vet ./...` pass. The independent generic candidate is `runtime/wireprobe-hunt-death-generic.exe`, SHA-256 `FE2188CA3C1A512277D37F4A7C3ED8A74F394B411032C7911C8670E5AAD04C02`; `runtime/quest3596-repair.json` now selects it. The shared source executable remains unchanged.

## 2026-11-02: restore the confirmed death contract on the active SQLite path

Quest 3596 is still registered by both `list/quest.lst` and `list/story90quest.lst` to `contents/2022/new_scenario_renewal/season_3/lufthafen/quest/lufthafen_15.qst`. Its current minimum level is 39 and its objective is `[hunt enemy] 93 -1 75043 1 1`, following quest 3594. Dungeon 93's quest maze 3 ends at map 76086, whose sole monster is source template 75043. The map starts `Action/CMT_2401.act`; cinematic 2401 plays `ACT12_GunBattle_outro.avi` and then destroys monster index 0 with `[IS REWARD] 1`. The original cinematic and its skip behavior remain unchanged.

The current bootstrap explicitly sets `questService.Local = gameStore`. Consequently, `EnemyDeath` uses `localEnemyDeath` and `huntMatch`, while the earlier `singleKillMatch` path still accepts confirmed scripted deaths. The local matcher had an unconditional `run.Unowned[entity]` rejection. `ConfirmDeath` legitimately marks a source monster reported with killer `0xFFFF` as both dead and unowned, so that rejection discarded the quest kill even though dungeon completion could proceed. A read-only query of the current SQLite state found character 2 with quest 3596 accepted, remaining progress 1, and model `single-hunt-enemy-remaining-v1`. No new packet capture of this failure was available; the current session event file was empty.

The source correction in [`internal/quest/enemy_death.go`](../../internal/quest/enemy_death.go) allows an unowned death only for `SingleHuntEnemy` within that existing matcher. It still requires an implemented matching quest or its owning main quest, the configured dungeon, a loaded run, a confirmed dead entity in the current source roster, its exact `SourceTemplate`, a combat monster and a physical rather than APC target. Counted, APC and wildcard hunts retain their owned-death requirement; multi-target and `SingleHuntMonster` paths are unchanged. The gateway still calls quest advancement only after a newly confirmed death. The SQLite transaction still checks accepted status, progress model, acceptance lifetime and the run/entity receipt.

Loot, experience and seeking-item grants retain their separate `!unowned` checks. This change neither converts a scripted death into a player-owned reward nor accepts every `0xFFFF` report as a hunt. It does not force a quest trigger or edit character progress, and it requires a new legitimate target death when replaying the currently pending quest. Natural cinematic completion and skipping use the same source death confirmation.

This section records the source correction only. No program tests or lint, client/server startup, restart, reload or game actions were performed. Formal build and normal deployment are owned by the integrating task; user verification must cover replaying this quest, skipping the cinematic, observing its 1/1 objective, submitting it and continuing the mainline. Existing saves are preserved.
