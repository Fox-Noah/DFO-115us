package pvf

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"
)

// tokensBitsEqual 逐字段比较两个 Token 序列；浮点用位模式比较以正确处理 NaN。
func tokensBitsEqual(a, b []Token) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Type != b[i].Type || a[i].Value != b[i].Value ||
			a[i].Text != b[i].Text || a[i].Reference != b[i].Reference {
			return false
		}
		if math.Float32bits(a[i].Number) != math.Float32bits(b[i].Number) {
			return false
		}
	}
	return true
}

func i32(v int64) Token { return Token{Type: 0, Value: int32(v)} }
func f32(v float32) Token {
	return Token{Type: 2, Value: int32(math.Float32bits(v)), Number: v}
}

func rawCell(tag byte, payload uint32) Token {
	t := Token{Type: tag, Value: int32(payload)}
	if tag == 2 {
		t.Number = math.Float32frombits(payload)
	}
	return t
}

func TestParseScriptTextDocument(t *testing.T) {
	doc := "#PVF_File\r\n" +
		"\r\n" +
		"[section]\r\n" +
		"`hello`\r\n" +
		"\t123\r\n" +
		"\t1.5\r\n" +
		"\t`-2.0`\r\n" +
		"\t{S08}key\r\n" +
		"\tplain\r\n" +
		"RAW\t0A4DC95E00\r\n" +
		"[/section]\r\n"
	got, err := ParseScriptText([]byte(doc))
	if err != nil {
		t.Fatalf("ParseScriptText: %v", err)
	}
	want := []Token{
		{Type: 3, Text: ""},
		{Type: 3, Text: "[section]"},
		{Type: 3, Text: "hello"},
		i32(123),
		f32(1.5),
		{Type: 6, Text: "-2.0"},
		{Type: 8, Reference: "key"},
		{Type: 6, Text: "plain"},
		rawCell(0x0A, binary.LittleEndian.Uint32([]byte{0x4D, 0xC9, 0x5E, 0x00})),
		{Type: 3, Text: "[/section]"},
	}
	if !tokensBitsEqual(got, want) {
		t.Fatalf("document mismatch:\n got %+v\nwant %+v", got, want)
	}

	// LF 与 CRLF 必须等价；BOM 容忍。
	lf := "#!/x ignored\n" // 首行不是 #PVF_File，按裸 S03 处理
	gotLF, err := ParseScriptText([]byte(lf))
	if err != nil || len(gotLF) != 1 || gotLF[0] != (Token{Type: 3, Text: "#!/x ignored"}) {
		t.Fatalf("non-header first line: %+v %v", gotLF, err)
	}

	bom := append([]byte{0xEF, 0xBB, 0xBF}, []byte("#PVF_File\n`x`\n")...)
	gotBOM, err := ParseScriptText(bom)
	if err != nil || len(gotBOM) != 1 || gotBOM[0] != (Token{Type: 3, Text: "x"}) {
		t.Fatalf("BOM tolerance: %+v %v", gotBOM, err)
	}
}

func TestParseScriptTextValueLines(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []Token
	}{
		{"empty value line", "#PVF_File\n\t\n", []Token{{Type: 6, Text: ""}}},
		{"two empty tabs", "#PVF_File\n\t\t\n", []Token{{Type: 6, Text: ""}}},
		{"int before float", "#PVF_File\n\t123\n", []Token{i32(123)}},
		{"pure number string backtick", "#PVF_File\n\t`123`\n", []Token{{Type: 6, Text: "123"}}},
		{"multi segment", "#PVF_File\n\t1\t2.5\t`s`\tword\n",
			[]Token{i32(1), f32(2.5), {Type: 6, Text: "s"}, {Type: 6, Text: "word"}}},
		{"leading empty segment skipped", "#PVF_File\n\t\t7\n", []Token{i32(7)}},
		{"s08 with escape", "#PVF_File\n\t{S08}a\\tb\n", []Token{{Type: 8, Reference: "a\tb"}}},
		{"s08 empty", "#PVF_File\n\t{S08}\n", []Token{{Type: 8, Reference: ""}}},
		{"single backtick is plain", "#PVF_File\n\t`\n", []Token{{Type: 6, Text: "`"}}},
		{"empty backticks", "#PVF_File\n\t``\n", []Token{{Type: 6, Text: ""}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseScriptText([]byte(tc.in))
			if err != nil {
				t.Fatalf("err: %v", err)
			}
			if !tokensBitsEqual(got, tc.want) {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
		})
	}
}

func TestParseScriptTextNumbers(t *testing.T) {
	// int64 溢出后落到 float；int32 截断用 unchecked 语义。
	cases := []struct {
		in   string
		want Token
	}{
		{"2147483648", i32(math.MinInt32)},                  // (int)2147483648 == -2147483648
		{"-2147483649", i32(2147483647)},                    // (int)-2147483649 == 2147483647
		{"4294967296", i32(0)},                              // 2^32 截断为 0
		{"99999999999999999999", f32(99999999999999999999)}, // long 溢出 → float
		{"NaN", f32(float32(math.NaN()))},                   // .NET/C# 都能识别
		{"Infinity", f32(float32(math.Inf(1)))},             // Go strconv 也识别，但显式特判
		{"-Infinity", f32(float32(math.Inf(-1)))},
		{"nan", f32(float32(math.NaN()))},        // 大小写不敏感
		{"1e999", f32(float32(math.Inf(1)))},     // 溢出 → +Inf（.NET Core 3.0+ 语义）
		{"0x1p4", Token{Type: 6, Text: "0x1p4"}}, // 十六进制浮点：.NET 不识别 → 普通串
		{"1_000", Token{Type: 6, Text: "1_000"}}, // 下划线：.NET 不识别 → 普通串
		{"1E-3", f32(0.001)},
		{".5", f32(0.5)},
		{"5.", f32(5)},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseScriptText([]byte("#PVF_File\n\t" + tc.in + "\n"))
			if err != nil {
				t.Fatalf("err: %v", err)
			}
			if len(got) != 1 || !tokensBitsEqual(got, []Token{tc.want}) {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
		})
	}
}

func TestParseDotNetInt(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"123", 123, true},
		{"+123", 123, true},
		{"-0", 0, true},
		{" 12 ", 12, true},
		{"1.5", 0, false},
		{"1e3", 0, false},
		{"0x10", 0, false},
		{"", 0, false},
		{"+", 0, false},
		{"99999999999999999999", 0, false},
		{"9223372036854775807", math.MaxInt64, true},
		{"9223372036854775808", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseDotNetInt(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("parseDotNetInt(%q) = (%d,%v), want (%d,%v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestParseDotNetFloat(t *testing.T) {
	cases := []struct {
		in   string
		want float32
		ok   bool
	}{
		{"1.5", 1.5, true},
		{"-2.0", -2.0, true},
		{"1E-3", 0.001, true},
		{".5", 0.5, true},
		{"5.", 5.0, true},
		{"3", 3.0, true},
		{"abc", 0, false},
		{"0x1p4", 0, false},
		{"1_000.0", 0, false},
		{"", 0, false},
		{"1e", 0, false},
		{"Infinity", float32(math.Inf(1)), true},
		{"-Infinity", float32(math.Inf(-1)), true},
		{"+Infinity", float32(math.Inf(1)), true},
		{"NaN", float32(math.NaN()), true},
		{"1e999", float32(math.Inf(1)), true},
	}
	for _, tc := range cases {
		got, ok := parseDotNetFloat(tc.in)
		if ok != tc.ok {
			t.Errorf("parseDotNetFloat(%q) ok=%v want %v", tc.in, ok, tc.ok)
			continue
		}
		if !ok {
			continue
		}
		if math.IsNaN(float64(tc.want)) {
			if !math.IsNaN(float64(got)) {
				t.Errorf("parseDotNetFloat(%q)=%v want NaN", tc.in, got)
			}
			continue
		}
		if got != tc.want {
			t.Errorf("parseDotNetFloat(%q)=%v want %v", tc.in, got, tc.want)
		}
	}
}

func TestEscapeUnescape(t *testing.T) {
	escCases := map[string]string{
		"a\\b":  "a\\\\b",
		"a\rb":  "a\\rb",
		"a\nb":  "a\\nb",
		"a\tb":  "a\\tb",
		"a`b":   "a\\`b",
		"plain": "plain",
	}
	for in, want := range escCases {
		if got := Escape(in); got != want {
			t.Errorf("Escape(%q)=%q want %q", in, got, want)
		}
	}
	unescCases := map[string]string{
		`a\\b`:  "a\\b",
		`a\rb`:  "a\rb",
		`a\nb`:  "a\nb",
		`a\tb`:  "a\tb",
		"a\\`b": "a`b",
		`\x`:    `\x`, // 未定义序列不吞字符
		`a\`:    `a\`, // 结尾孤立反斜杠保留
	}
	for in, want := range unescCases {
		if got := Unescape(in); got != want {
			t.Errorf("Unescape(%q)=%q want %q", in, got, want)
		}
	}
	// 往返：Escape→Unescape 必须还原（对含所有特殊字符的串）。
	original := "back\\slash\ttab\nnew\rret`tick"
	if got := Unescape(Escape(original)); got != original {
		t.Fatalf("roundtrip = %q want %q", got, original)
	}
}

func TestParseScriptTextRawUnknownTag(t *testing.T) {
	got, err := ParseScriptText([]byte("#PVF_File\nRAW\t0A01000000\n"))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	want := []Token{{Type: 0x0A, Value: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v want %+v", got, want)
	}
	// 非法 hex → 显式错误。
	if _, err := ParseScriptText([]byte("#PVF_File\nRAW\t0AZ1\n")); err == nil {
		t.Fatalf("expected error for invalid RAW hex")
	}
}

func TestRenderScriptTextMatchesDecodeSemantics(t *testing.T) {
	tokens := []Token{
		i32(7), f32(1.25), {Type: 3, Text: "[tag]"}, {Type: 6, Text: "str"},
		{Type: 8, Reference: "ref"}, {Type: 5}, {Type: 7}, {Type: 0x0A, Value: 3},
	}
	got := renderScriptText(tokens)
	want := "7 " + "1.25 " + "\n[tag]\n" + "`str` " + "\n{5=``}" + "\n{7=``}"
	if got != want {
		t.Fatalf("renderScriptText = %q want %q", got, want)
	}
}
