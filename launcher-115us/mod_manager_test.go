package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModSelectionDependencies(t *testing.T) {
	m := modSelection{}
	m.toggleChinese()
	if !m.host || !m.chinese {
		t.Fatal("中文输入应自动启用框架")
	}
	m.toggleHost()
	if m.host || m.chinese {
		t.Fatal("关闭框架应同时关闭中文输入")
	}
	m.toggleHost()
	if !m.host || m.chinese {
		t.Fatal("只启用框架不应自动启用中文输入")
	}
	m.toggleChinese()
	m.toggleChinese()
	if !m.host || m.chinese {
		t.Fatal("关闭中文输入应保留已启用的框架")
	}
}

func TestModConfigPersistence(t *testing.T) {
	dir := t.TempDir()
	if m, err := readModSelection(dir); err != nil || m != (modSelection{}) {
		t.Fatalf("缺配置应默认全部关闭: %+v %v", m, err)
	}
	if _, err := os.Stat(modConfigPath(dir)); !os.IsNotExist(err) {
		t.Fatal("读取缺配置不应写入文件")
	}
	for _, want := range []modSelection{{}, {host: true}, {host: true, chinese: true}, {}} {
		if err := saveModSelection(dir, want); err != nil {
			t.Fatal(err)
		}
		got, err := readModSelection(dir)
		if err != nil || got != want {
			t.Fatalf("保存回读: got %+v, want %+v, err %v", got, want, err)
		}
		b, err := os.ReadFile(modConfigPath(dir))
		if err != nil {
			t.Fatal(err)
		}
		var c modConfig
		if err := json.Unmarshal(b, &c); err != nil || c.Schema != 1 || c.Recurse || c.AutoDiscover ||
			len(c.Plugins) != 1 || c.Plugins[0].Path != chineseInputDLL || !c.Plugins[0].Entrypoint {
			t.Fatalf("消费者契约不符: %s, %v", b, err)
		}
	}
}

func TestModConfigRejectsInvalid(t *testing.T) {
	valid, _ := json.Marshal((modSelection{host: true, chinese: true}).config())
	tests := map[string]string{
		"syntax":       "{",
		"missing":      `{}`,
		"schema":       strings.Replace(string(valid), `"schema":1`, `"schema":2`, 1),
		"discover":     strings.Replace(string(valid), `"autoDiscover":false`, `"autoDiscover":true`, 1),
		"recurse":      strings.Replace(string(valid), `"recurse":false`, `"recurse":true`, 1),
		"path":         strings.Replace(string(valid), chineseInputDLL, "../Other.dll", 1),
		"name":         strings.Replace(string(valid), "中文输入支持", "qol.chinese-input-probe", 1),
		"entrypoint":   strings.Replace(string(valid), `"entrypoint":true`, `"entrypoint":false`, 1),
		"dependency":   strings.Replace(string(valid), `"hostEnabled":true`, `"hostEnabled":false`, 1),
		"null":         strings.Replace(string(valid), `"enabled":true`, `"enabled":null`, 1),
		"unknown":      strings.Replace(string(valid), `"schema":1`, `"schema":1,"extra":true`, 1),
		"duplicate":    strings.Replace(string(valid), `"hostEnabled":true`, `"hostEnabled":false,"hostEnabled":true`, 1),
		"case variant": strings.Replace(string(valid), `"hostEnabled"`, `"HostEnabled"`, 1),
		"trailing":     string(valid) + `{}`,
		"extra plugin": strings.Replace(string(valid), `}]`, `},{"name":"其他模组","path":"Other.dll","enabled":true,"entrypoint":true}]`, 1),
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			if got, err := parseModSelection([]byte(input)); err == nil || got != (modSelection{}) {
				t.Fatalf("非法配置不应加载: %+v %v", got, err)
			}
		})
	}
}

func TestModManagerSaveErrorKeepsSelection(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".115us-mods"), []byte("occupied path"), 0o644); err != nil {
		t.Fatal(err)
	}
	selection := modSelection{host: true, chinese: true}
	a := &app{p: paths{clientDir: dir}, mods: &modManagerView{selection: selection}}
	a.modManagerAction(hvModsSave)
	if !a.mods.messageErr || a.mods.selection != selection || a.mods.saved != (modSelection{}) {
		t.Fatal("保存失败应显示中文错误，并保留未保存的选择")
	}
}

func TestModManagerActionsSaveWithoutRuntime(t *testing.T) {
	dir := t.TempDir()
	a := &app{p: paths{clientDir: dir}}
	a.openModManager()
	a.modManagerAction(hvModsChinese)
	if a.mods.selection != (modSelection{host: true, chinese: true}) {
		t.Fatal("页面依赖关联失败")
	}
	if _, err := os.Stat(modConfigPath(dir)); !os.IsNotExist(err) {
		t.Fatal("未保存的选择不应写入")
	}
	a.cli = cliRunning // Only a state fixture; no process or window is created.
	a.modManagerAction(hvModsSave)
	if got, err := readModSelection(dir); err != nil || got != a.mods.selection || a.cli != cliRunning {
		t.Fatalf("运行状态下保存失败: %+v %v", got, err)
	}
	a.modManagerAction(hvModsHost)
	a.modManagerAction(hvModsBack)
	a.openModManager()
	if a.mods.selection != (modSelection{host: true, chinese: true}) {
		t.Fatal("返回应放弃未保存的修改")
	}
	if err := os.WriteFile(modConfigPath(dir), []byte("bad config"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.openModManager()
	a.modManagerAction(hvModsChinese)
	a.modManagerAction(hvModsSave)
	b, _ := os.ReadFile(modConfigPath(dir))
	if !a.mods.loadError || string(b) != "bad config" || a.mods.selection != (modSelection{}) {
		t.Fatal("非法配置应报错且不能静默重写或启用")
	}
	a.modManagerAction(hvModsReset)
	if a.mods.loadError || a.mods.selection != (modSelection{}) {
		t.Fatal("明确重置操作应保存全部关闭")
	}
	if got, err := readModSelection(dir); err != nil || got != (modSelection{}) {
		t.Fatalf("重置回读失败: %+v %v", got, err)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, ".115us-mods", "*.tmp")); len(files) != 0 {
		t.Fatal("保存不应留下临时文件")
	}
}
