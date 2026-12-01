# EXE 字符串混淆（xorstr）与解码方法

样本：`DFO.exe`（258,972,712 B，x64，ImageBase 0x140000000）。
首次完整取证：2026-09-22 字体栈线（DNF复刻），产物 （已作废）。

## 已证机制

1. 几乎所有 UI/文件路径/遥测字符串以**加密 blob** 存于 `.rdata`，运行时经
   "标记派发 + 解密 + TLS 缓存"取出；明文扫描只能命中少数串。
2. blob 布局：`u8 tag | u8 lenfield | u16 chk | ciphertext`。
   长度 `n = (((lenfield<<7 | lenfield) ^ chk) * 字符宽)`；4 字节块滚动 XOR
   （`key = c | 0x9A714CA0`，更新 `key = key*0x1003F + plain32`），尾部逐字节
   `key*0x107 + plain`。
3. 派发 stub 按字符尺寸分两个：`0x146E8C7D0`（wchar，edx=2；`word[rcx]==0x2CA1`
   → 明文内嵌串直接返回 `rcx+4`）与 char 版 `0x146E8C7AA` 邻域（edx=1）。
   解码器本体 `0x146E8C490`：TLS(gs:[0x58]) 线程缓存表 → FNV-1a
   （0xCBF29CE484222325/0x100000001B3）按 blob 指针查缓存，miss 解密入表。
   该缓存是**字符串解密缓存**，不是字形缓存。
4. 已解码约 **199,221 条**（185 条解析失败），含大量
   `D:\Work\Jenkins5\src\DNFClient\...` 源文件路径 → 可直接给函数定名。

## 用法（可重放）

- 全量解码文本：（已作废）
  （格式 "VA <TAB> 解码文本"；grep 字符串 → 得 VA → `ripref.py` 找引用点）。
- 解码器脚本：`字体栈\dump_xorstr.py`；机制反汇编：`tagparse_146e8c490.asm`。
- 注意同名字符串对象可能在 .data 有多份编码副本（属性绑定按内容匹配，
  ripref 只能关联到特定 VA——查不到引用不排除其它副本被用）。

## 对取证的意义

- 找函数归属：先 grep xorstr_all.txt 的 `D:\Work\Jenkins5\src\` 路径与遥测串
  （如 `CNSelectCharacterModule::onReceiveCharacterInfo`）拿 VA → ripref → 反汇编邻域。
- 明文搜不到的机制字符串一律先怀疑 xorstr；`pe.cstr()` 只覆盖明文。

跨版本指引：90CN `D:\Game\DNF\90-CNC\DNF.exe` 是 PE32，兼有明文和同家族滚动 XOR；其 char/wchar stub、调用约定与 VA 不同，当前索引和失败边界见 [`90CN EXE 字符串与定向取证`](../../90-CNC/知识区/EXE字符串与定向取证.md)。
