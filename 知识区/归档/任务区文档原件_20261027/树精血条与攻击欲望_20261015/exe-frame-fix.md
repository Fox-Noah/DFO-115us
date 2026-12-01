# EXE 补丁：显式血条外框缩短漏网点修复

文件：`.\DFO.exe`（打补丁前 SHA256 `96998e2475738790…` → 补丁后 `9939ec4463a5c3d5eef82ed1d85f5f97c0b20a0669b714e1d9dfc70a6651db66`，246,480,896 字节）

## 机制

`[hp gauge control]` 显式副本刷新函数中，外框宽 `UI1E0` 有两个写入点：

- `0x145229f7b`：`UI1E0 = min(UI340, UI138)` —— 9-30 补丁已修
- `0x14522a162`：`UI1E0 = UI138`（满标准宽）—— 显式分支（`UI8D8!=0`）每次刷新后段执行，覆盖前一点

后果：所有配了显式 gauge 的副本，外框恒为满宽，填充=HP/每管 → HP<每管 的怪露"填不满的空尾"；无显式配置的默认路径图（UI8D8==0 跳过）不受影响——与"低级图短血条正常"一致。

## 改动（FOA=文件偏移）

### 1. 钩子：FOA `0x522A15C`（VA `0x14522a15c`），24 字节

原字节：

```
8b 87 38 01 00 00   mov eax, [rdi+0x138]
89 87 e0 01 00 00   mov [rdi+0x1e0], eax
8b 87 d8 08 00 00   mov eax, [rdi+0x8d8]
89 87 d8 04 00 00   mov [rdi+0x4d8], eax
```

新字节：

```
e9 <rel32>          jmp 0x149185D65
90 ×19              nop ×19（覆盖原块尾部死区至 0x14522a173）
```

### 2. 代码洞：FOA `0x9185D65`（VA `0x149185D65`），50 字节，紧跟既有 leaf(0x149185D00..D65)

```
48 d1 e8               shr rax, 1                    ; rax = MaxHP（原 add rax,rax 的 2M 还原）
48 63 8f d8 08 00 00   movsxd rcx, dword [rdi+0x8d8] ; rcx = 每管值 vpl
89 8f d8 04 00 00      mov [rdi+0x4d8], ecx          ; UI4D8 = vpl（搬移原写）
4c 63 87 38 01 00 00   movsxd r8, dword [rdi+0x138]  ; r8 = 标准宽 W
49 0f af c0            imul rax, r8                  ; rax = MaxHP×W
31 d2                  xor edx, edx
48 f7 f1               div rcx                       ; rax = MaxHP×W/vpl = extent
4c 39 c0               cmp rax, r8
49 0f 47 c0            cmova rax, r8                 ; rax = min(extent, W)
89 87 e0 01 00 00      mov [rdi+0x1e0], eax          ; UI1E0 = min(W, MaxHP/vpl×W)
e9 <rel32>             jmp 0x14522a174               ; 回到 je 落空分支之后
```

即 9-30 补丁的 min() 语义在显式分支同样生效：`UI1E0 = min(标准宽, MaxHP/每管×标准宽)`。
`UI340=2×MaxHP`（段激活门）与 `UI4D8=vpl` 语义不变；多管怪每段仍满宽轨道+末管部分填充（标准多管样式）。

### 3. PE 头：`.text` VirtualSize `0x9184d65 → 0x9185000`

洞落在 .text raw 尾部既有全零填充区（rp+0x9184d65..+0x9184fff，667B），VirtualSize 扩到 raw 边界使其被装载。偏移：PE sec hdr +8。

## 回滚

方式 A（推荐）：`restore-exe-frame-fix.py` —— 把 FOA 0x522A15C 的 24 字节写回原字节、.text VirtualSize 写回 `0x9184d65`。洞中字节留着也无害（不再有跳转指入）。
方式 B：按上方"原字节"手工回写 0x522A15C..0x522A173 与 PE 头。

不留 exe 备份文件，按项目规则只用字节级差异恢复。
