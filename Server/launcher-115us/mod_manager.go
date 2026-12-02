package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const chineseInputDLL = "ChineseInputProbe.dll"

// The manager edits the same explicit allowlist that the client host consumes.
// It never scans plugin directories, downloads code or changes loaded DLLs.
type modSelection struct {
	host    bool
	chinese bool
}

func (m *modSelection) toggleHost() {
	m.host = !m.host
	if !m.host {
		m.chinese = false
	}
}

func (m *modSelection) toggleChinese() {
	m.chinese = !m.chinese
	if m.chinese {
		m.host = true
	}
}

type modPluginConfig struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Enabled    bool   `json:"enabled"`
	Entrypoint bool   `json:"entrypoint"`
}

type modConfig struct {
	Schema       int               `json:"schema"`
	HostEnabled  bool              `json:"hostEnabled"`
	Recurse      bool              `json:"recurse"`
	AutoDiscover bool              `json:"autoDiscover"`
	Plugins      []modPluginConfig `json:"plugins"`
}

func (m modSelection) config() modConfig {
	return modConfig{Schema: 1, HostEnabled: m.host, Plugins: []modPluginConfig{
		{Name: "中文输入支持", Path: chineseInputDLL, Enabled: m.chinese, Entrypoint: true},
	}}
}

func modConfigPath(clientDir string) string {
	return filepath.Join(clientDir, ".115us-mods", "plugins.json")
}

func readModSelection(clientDir string) (modSelection, error) {
	b, err := os.ReadFile(modConfigPath(clientDir))
	if os.IsNotExist(err) {
		return modSelection{}, nil
	}
	if err != nil {
		return modSelection{}, fmt.Errorf("无法读取模组设置，请检查文件访问权限")
	}
	return parseModSelection(b)
}

// Flutter uses the same validation and persistence as the native mod manager.
func (c *coreServer) modSettings(method string, args map[string]any) (map[string]any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	clientDir := c.p.clientDir
	if clientDir == "" {
		return nil, fmt.Errorf("未找到客户端目录")
	}

	selection := modSelection{}
	var err error
	if method != "resetModSettings" {
		selection, err = readModSelection(clientDir)
		if err != nil {
			return nil, err
		}
	}
	if method == "setModSwitch" {
		enabled, ok := args["enabled"].(bool)
		if !ok {
			return nil, fmt.Errorf("模组开关缺少有效状态")
		}
		switch args["mod"] {
		case "host":
			if selection.host != enabled {
				selection.toggleHost()
			}
		case "chinese":
			if selection.chinese != enabled {
				selection.toggleChinese()
			}
		default:
			return nil, fmt.Errorf("未知模组")
		}
	}
	if method != "modSettings" {
		if err := saveModSelection(clientDir, selection); err != nil {
			return nil, err
		}
	}
	return map[string]any{"hostEnabled": selection.host, "chineseEnabled": selection.chinese}, nil
}

func parseModSelection(b []byte) (modSelection, error) {
	if err := validateModJSONKeys(b); err != nil {
		return modSelection{}, fmt.Errorf("模组设置格式无效，请重置为全部关闭")
	}
	// Pointer fields distinguish an omitted setting from an explicit false.
	var wire struct {
		Schema       *int  `json:"schema"`
		HostEnabled  *bool `json:"hostEnabled"`
		Recurse      *bool `json:"recurse"`
		AutoDiscover *bool `json:"autoDiscover"`
		Plugins      []struct {
			Name       *string `json:"name"`
			Path       *string `json:"path"`
			Enabled    *bool   `json:"enabled"`
			Entrypoint *bool   `json:"entrypoint"`
		} `json:"plugins"`
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&wire); err != nil {
		return modSelection{}, fmt.Errorf("模组设置格式无效，请重置为全部关闭")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return modSelection{}, fmt.Errorf("模组设置包含多余内容，请重置为全部关闭")
	}
	if wire.Schema == nil || *wire.Schema != 1 || wire.HostEnabled == nil ||
		wire.Recurse == nil || *wire.Recurse || wire.AutoDiscover == nil || *wire.AutoDiscover || len(wire.Plugins) != 1 {
		return modSelection{}, fmt.Errorf("模组设置不符合当前管理规则，请重置为全部关闭")
	}
	p := wire.Plugins[0]
	if p.Name == nil || *p.Name != "中文输入支持" || p.Path == nil || *p.Path != chineseInputDLL ||
		p.Enabled == nil || p.Entrypoint == nil || !*p.Entrypoint {
		return modSelection{}, fmt.Errorf("模组列表包含不支持的项目，请重置为全部关闭")
	}
	if *p.Enabled && !*wire.HostEnabled {
		return modSelection{}, fmt.Errorf("中文输入支持需要客户端插件框架，请重置后重新选择")
	}
	return modSelection{host: *wire.HostEnabled, chinese: *p.Enabled}, nil
}

// Reject ambiguous duplicates and case variants before encoding/json's typed
// decoder (which otherwise accepts both). The DLL consumer uses these exact keys.
func validateModJSONKeys(b []byte) error {
	d := json.NewDecoder(bytes.NewReader(b))
	var visit func() error
	visit = func() error {
		token, err := d.Token()
		if err != nil {
			return err
		}
		switch token {
		case json.Delim('{'):
			keys := map[string]bool{}
			for d.More() {
				keyToken, err := d.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok || keys[key] {
					return fmt.Errorf("重复字段")
				}
				switch key {
				case "schema", "hostEnabled", "recurse", "autoDiscover", "plugins", "name", "path", "enabled", "entrypoint":
				default:
					return fmt.Errorf("未知字段")
				}
				keys[key] = true
				if err := visit(); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		case json.Delim('['):
			for d.More() {
				if err := visit(); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		}
		return nil
	}
	return visit()
}

func saveModSelection(clientDir string, m modSelection) error {
	if m.chinese && !m.host {
		return fmt.Errorf("中文输入支持需要客户端插件框架")
	}
	b, err := json.MarshalIndent(m.config(), "", "  ")
	if err != nil {
		return err
	}
	path := modConfigPath(clientDir)
	if err = os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("无法创建模组设置目录，请检查写入权限")
	}
	f, err := os.CreateTemp(filepath.Dir(path), "plugins-*.tmp")
	if err != nil {
		return fmt.Errorf("无法保存模组设置，请检查写入权限")
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, err = f.Write(append(b, '\n'))
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		return fmt.Errorf("保存未完成，原设置已保留，请检查写入权限后重试")
	}
	return nil
}

type modManagerView struct {
	selection  modSelection
	saved      modSelection
	loadError  bool
	message    string
	messageErr bool
	scroll     float32
	items      []modListItem // nil selects the two approved items; fixtures may supply any row count.
}

func (a *app) openModManager() {
	m, err := readModSelection(a.p.clientDir)
	view := &modManagerView{selection: m, saved: m}
	if err != nil {
		view.loadError, view.messageErr, view.message = true, true, err.Error()
	}
	a.mu.Lock()
	if a.overlay == nil && !a.closePending {
		a.mods = view
		a.hover, a.pressed = hvNone, hvNone
	}
	a.mu.Unlock()
	a.invalidateView()
}

func (a *app) modManagerAction(hv hoverKind) {
	a.mu.Lock()
	view := a.mods
	if view == nil || a.overlay != nil || a.closePending {
		a.mu.Unlock()
		return
	}
	if hv >= hvModsRowBase {
		index := int(hv - hvModsRowBase)
		items := view.listItems()
		if index >= len(items) {
			a.mu.Unlock()
			return
		}
		hv = items[index].action
	}
	switch hv {
	case hvModsBack:
		a.mods = nil
	case hvModsHost, hvModsChinese:
		if !view.loadError {
			if hv == hvModsHost {
				view.selection.toggleHost()
			} else {
				view.selection.toggleChinese()
			}
			view.message, view.messageErr = "", false
		}
	case hvModsSave, hvModsReset:
		if view.loadError && hv != hvModsReset {
			break
		}
		selection := view.selection
		if hv == hvModsReset {
			selection = modSelection{}
		}
		if err := saveModSelection(a.p.clientDir, selection); err != nil {
			view.message, view.messageErr = err.Error(), true
		} else {
			view.selection, view.saved, view.loadError = selection, selection, false
			view.message = "设置已保存，下次游戏启动生效"
			view.messageErr = false
		}
	}
	a.mu.Unlock()
	a.invalidateView()
}
