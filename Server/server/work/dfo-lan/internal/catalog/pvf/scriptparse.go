package pvf

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// 本文件实现「经典脚本文本 → 5 字节单元格 Token 流」的解析器，
// 逐字符复刻 C# Pvf110Compiled.FromText（D:/Game/DNF/pvfUtility/SourceLibraries/
// Pvf110.Core/Pvf110Compiled.cs）。它是里程碑 1 的核心：只有 type-1 条目在磁盘上是
// 经典文本，需要还原成与二进制 Tokens() 等价的单元格序列。
//
// 与 C# 的关键差异（均为「文本源没有名称池偏移」的必然结果，且被 §3.5/§5.3 认可）：
//   - C# 对 S03/S06/S08 写入的是名称池 offset；文本源没有池，因此：
//     Type 3/6 → 直接填 Text；Type 8 → 直接填 Reference；Value 一律占位 0。
//     消费方比对这些字段时必须跳过 Value（见 scriptcrosscheck_test.go 的比对规则）。
//   - C# FromText 会因「字符串不在名称池」抛异常；文本源无池，故不抛。

// ParseScriptText 把 script/ 下 type-1 条目的经典文本解析为单元格序列。
//
// 语法完全对齐 FromText：
//   - 容忍 UTF-8 BOM（C# 由 File.ReadAllText 剥离；此处直接读字节，故自行剥离）。
//   - 首行（去行尾 \r 后）等于 "#PVF_File" 则跳过。
//   - 按 '\n' 切分，逐行去行尾 '\r'（CRLF/LF 均可）；文件末尾换行产生的空元素丢弃。
//   - 行间空行 → S03 空字符串；裸行（如 [tag]）→ S03；整行反引号 → S03。
//   - "\t" 开头行按 '\t' 切段（空段跳过）：
//     {S08} 前缀 → S08；反引号段 → S06（内层）；整数 → I32；浮点 → F32；
//     其余普通串 → S06；整行仅 "\t"（无任何非空段）→ S06 空字符串。
//   - "RAW\t" + hex → 原样拼回 5 字节单元格（含未知 tag，如 0x0A）。
func ParseScriptText(data []byte) ([]Token, error) {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:] // UTF-8 BOM 容忍
	}
	parts := strings.Split(string(data), "\n")
	last := len(parts)
	if last > 0 && len(parts[last-1]) == 0 {
		last-- // 丢弃文件末尾换行产生的空元素
	}
	start := 0
	if last > 0 && strings.TrimRight(parts[0], "\r") == "#PVF_File" {
		start = 1 // 经典脚本头，非 token
	}
	tokens := make([]Token, 0, last)
	for i := start; i < last; i++ {
		line := parts[i]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if strings.HasPrefix(line, "RAW\t") {
			raw, err := hex.DecodeString(line[4:])
			if err != nil {
				return nil, fmt.Errorf("%w: RAW line is not hex: %q", ErrInvalidArchive, line)
			}
			tokens = appendRawCells(tokens, raw)
			continue
		}
		if len(line) == 0 {
			tokens = append(tokens, Token{Type: 3, Text: ""}) // S03 空字符串
			continue
		}
		if line[0] == '\t' {
			any := false
			for _, seg := range strings.Split(line, "\t") {
				if len(seg) == 0 {
					continue
				}
				any = true
				switch {
				case strings.HasPrefix(seg, "{S08}"):
					tokens = append(tokens, Token{Type: 8, Reference: Unescape(seg[5:])})
				case isBacktickWrapped(seg):
					tokens = append(tokens, Token{Type: 6, Text: Unescape(seg[1 : len(seg)-1])})
				default:
					if iv, ok := parseDotNetInt(seg); ok {
						tokens = append(tokens, Token{Type: 0, Value: int32(iv)}) // unchecked((int)iv)
						continue
					}
					if fv, ok := parseDotNetFloat(seg); ok {
						tokens = append(tokens, Token{Type: 2, Value: int32(math.Float32bits(fv)), Number: fv})
						continue
					}
					tokens = append(tokens, Token{Type: 6, Text: Unescape(seg)})
				}
			}
			if !any {
				tokens = append(tokens, Token{Type: 6, Text: ""}) // 整行只有一个 "\t"
			}
			continue
		}
		// 字符串行：反引号包裹或裸文本（如 [标签]），两者同归 S03。
		if isBacktickWrapped(line) {
			tokens = append(tokens, Token{Type: 3, Text: Unescape(line[1 : len(line)-1])})
		} else {
			tokens = append(tokens, Token{Type: 3, Text: Unescape(line)})
		}
	}
	return tokens, nil
}

// appendRawCells 把 RAW 行还原的原始字节按 5 字节单元格切分。
// 与二进制 TokensFromRaw 一致：Type 2 补 Number；未知 tag（如 0x0A）只保留 Type/Value。
// 文本源没有名称池，故 3/6/8 无法填 Text/Reference（生成器不会对这几个 tag 走 RAW 分支）。
// 末尾不足 5 字节的残片（仅畸形文本才会出现）按 C# DecodeTokens 的兜底产出 0xFF token。
func appendRawCells(dst []Token, raw []byte) []Token {
	for off := 0; off+5 <= len(raw); off += 5 {
		t := Token{Type: raw[off], Value: int32(binary.LittleEndian.Uint32(raw[off+1 : off+5]))}
		if t.Type == 2 {
			t.Number = math.Float32frombits(uint32(t.Value))
		}
		dst = append(dst, t)
	}
	if rem := len(raw) % 5; rem != 0 {
		tail := raw[len(raw)-rem:]
		var cell [5]byte
		copy(cell[:], tail)
		dst = append(dst, Token{Type: 0xFF, Value: int32(binary.LittleEndian.Uint32(cell[1:]))})
	}
	return dst
}

func isBacktickWrapped(s string) bool {
	return len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`'
}

// Unescape 反转义 Escape 的输出（C# 单遍扫描语义）：
// 识别 \\ \r \n \t \`；其余 "\x" 未定义序列原样保留（反斜杠与字符都不吞）。
func Unescape(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			case 'r':
				b.WriteByte('\r')
				i++
				continue
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case '`':
				b.WriteByte('`')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// Escape 复刻 C# Escape：先转义反斜杠，再转义 \r \n \t 与反引号。
func Escape(s string) string {
	if !strings.ContainsAny(s, "\\\r\n\t`") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '\r':
			b.WriteString(`\r`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '`':
			b.WriteString("\\`")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// parseDotNetInt 复刻 C# long.TryParse(s, NumberStyles.Integer, InvariantCulture)。
// NumberStyles.Integer = AllowLeadingWhite | AllowTrailingWhite | AllowLeadingSign，
// 即「两端可含 .NET 空白 + 可选正负号 + 十进制数字」，无小数点/千分位/十六进制。
// 超出 int64 范围返回 false（随后会落到 float 分支），调用方用 unchecked 截断为 int32。
func parseDotNetInt(s string) (int64, bool) {
	core := trimDotNetSpace(s)
	if core == "" {
		return 0, false
	}
	i := 0
	if core[0] == '+' || core[0] == '-' {
		i = 1
	}
	if i == len(core) {
		return 0, false
	}
	for j := i; j < len(core); j++ {
		if core[j] < '0' || core[j] > '9' {
			return 0, false
		}
	}
	v, err := strconv.ParseInt(core, 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// parseDotNetFloat 复刻 C# float.TryParse(s, NumberStyles.Float, InvariantCulture)。
// NumberStyles.Float = AllowLeadingWhite | AllowTrailingWhite | AllowLeadingSign |
// AllowDecimalPoint | AllowExponent。.NET Core 3.0+ 识别 Infinity/-Infinity/NaN
// （大小写不敏感），且溢出返回 ±Infinity（true）、下溢返回 0（true）——与 IEEE 一致。
// Go 的 strconv.ParseFloat 也识别 Inf/Infinity/NaN 且带 ErrRange，但语法更宽
// （十六进制浮点、下划线），故先按 .NET 文法校验再解析。
func parseDotNetFloat(s string) (float32, bool) {
	core := trimDotNetSpace(s)
	if core == "" {
		return 0, false
	}
	switch strings.ToLower(core) {
	case "infinity", "+infinity":
		return float32(math.Inf(1)), true
	case "-infinity":
		return float32(math.Inf(-1)), true
	case "nan":
		return float32(math.NaN()), true
	}
	if !isDotNetFloatGrammar(core) {
		return 0, false
	}
	v, err := strconv.ParseFloat(core, 32)
	if err != nil {
		// 接受 IEEE 溢出/下溢（与 .NET Core 3.0+ 一致）：仅在非 ErrRange 时判失败。
		if ne, ok := err.(*strconv.NumError); !ok || ne.Err != strconv.ErrRange {
			return 0, false
		}
	}
	return float32(v), true
}

// isDotNetFloatGrammar 校验 .NET NumberStyles.Float 的小数文法：
//
//	[+-]? ( digits [ '.' digits? ] | '.' digits ) ( [eE] [+-]? digits )?
func isDotNetFloatGrammar(s string) bool {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && isASCIIDigit(s[i]) {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && isASCIIDigit(s[i]) {
			i++
			digits++
		}
	}
	if digits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		expDigits := 0
		for i < len(s) && isASCIIDigit(s[i]) {
			i++
			expDigits++
		}
		if expDigits == 0 {
			return false
		}
	}
	return i == len(s)
}

func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }

// trimDotNetSpace 去掉两端 .NET char.IsWhiteSpace 认定的空白字符。
func trimDotNetSpace(s string) string {
	start, end := 0, len(s)
	for start < end {
		r, size := utf8.DecodeRuneInString(s[start:end])
		if !isDotNetSpace(r) {
			break
		}
		start += size
	}
	for end > start {
		r, size := utf8.DecodeLastRuneInString(s[start:end])
		if !isDotNetSpace(r) {
			break
		}
		end -= size
	}
	return s[start:end]
}

// isDotNetSpace 复刻 .NET char.IsWhiteSpace。
func isDotNetSpace(r rune) bool {
	switch {
	case r >= 0x09 && r <= 0x0D:
		return true
	case r == 0x20 || r == 0x85 || r == 0xA0 || r == 0x1680:
		return true
	case r >= 0x2000 && r <= 0x200A:
		return true
	case r == 0x2028 || r == 0x2029 || r == 0x202F || r == 0x205F || r == 0x3000:
		return true
	}
	return false
}
