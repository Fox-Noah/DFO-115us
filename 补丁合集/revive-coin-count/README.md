# Native revive quota window

Independently reviewed correction for the finite quota paths of Type315 (`USE_COIN_WINDOW_VER2`), including the existing finite special-flag branches. The current mode producer chooses mode4 (`Normal`) at two MOV instructions. Existing mode1 selects `NormalCoinCount` and runs the existing limit-minus-used text consumer. Application status belongs to the task report.

| Instruction VA | Original | Candidate | Written byte |
|---|---|---|---|
| 1455968BC | BB 04 00 00 00 | BB 01 00 00 00 | 1455968BD: 04 → 01 |
| 1455969EA | BB 04 00 00 00 | BB 01 00 00 00 | 1455969EB: 04 → 01 |

The first path calls the fallback DGN `[character coin limit]` getter `1455953B0`; the following `cmove` still selects mode0 for unlimited `-1`. The second path uses the primary DGN `[coin limit]` getter `1455959B0` and its qualification gate. These field identities are proven by the real parser tag dispatch, not adjacent tag-registration code. No getter, count writer, wallet, success gate, instruction length or branch target changes. Later native special modes retain their precedence, including party-member count11, raid15, time16, free coin8/9, list-mode12 and the later separate mode4 assignment. The second site's incoming finite special-flag branches are part of the reviewed scope.

`patch.py` imports the existing exact-range guarded writer from `../basic-attack-scale/patch.py`. Prepare binds the complete affected producer/consumer ranges and records the original two bytes. Apply/revert performs an in-place same-handle guarded write/readback and refuses while this exact client image is running; no EXE copy is made. An unrelated patch outside the bound ranges can coexist. Review must close before apply.

From the 115US root, with the actual interpreter:

```powershell
& 'python' 补丁合集/revive-coin-count/patch.py check --client DFO.exe --manifest '补丁合集/revive-coin-count/revive-count-manifest.json'
& 'python' 补丁合集/revive-coin-count/test_native.py --client DFO.exe --manifest '补丁合集/revive-coin-count/revive-count-manifest.json'
```

The same arguments with `apply` or `revert` write only the two declared bytes. If an I/O failure leaves a mixed before/after state, `recover` validates all nonmutable guards and both byte values through the same file handle before restoring only bytes that are exactly `01` to `04`; any unknown byte refuses all writes. Recovery also accepts a complete after or already-before state. Two separate file writes cannot be promised atomic; recovery is idempotent for known states. `test_recovery.py` verifies both mixed combinations and rejection on unknown byte/guard drift using a synthetic small PE, without copying the actual EXE.

The bounded native-byte test executes the exact finite assignment/CMP/CMOVE block for -1,0,1,3 and checks the second MOV preserves flags; it does not replace user gameplay acceptance. Source mapping, normal NOTI32 state1/ACK41 successful revival counters, unresolved lifetime boundaries and delivery status are tracked in [知识区/04_成长任务与地区](../../知识区/04_成长任务与地区.md) and [07_未决项与验收台账](../../知识区/07_未决项与验收台账.md). Death state0 does not enter the ordinary used counter increment.
