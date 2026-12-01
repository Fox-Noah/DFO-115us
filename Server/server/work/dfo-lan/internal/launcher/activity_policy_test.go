package launcher

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestActivityProfileFlagsReachServerAndRejectInvalidValues(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "profile.json")
	keys := []string{"DFO_EVENT_INFO_ACTIVITY", "DFO_EVENT_INFO_ATTENDANCE", "DFO_EVENT_INFO_HONEYTIME", "DFO_EVENT_INFO_ARADPASS", "DFO_BOOSTUP_EVENT"}
	for _, key := range keys {
		for _, value := range []any{"0", "1", "false", false, 0} {
			data, err := json.Marshal(map[string]any{"binary": "server.exe", "environment": map[string]any{key: value}})
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			profile, err := LoadProfile(path, root)
			valid := value == "0" || value == "1"
			if !valid {
				if err == nil {
					t.Fatalf("%s accepted invalid profile value %#v", key, value)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s=%s: %v", key, value, err)
			}
			env := BuildServerEnv([]string{key + "=inherited"}, profile.Env, false)
			if strings.Count(strings.Join(env, "\n"), key+"=") != 1 || !strings.Contains(strings.Join(env, "\n"), key+"="+value.(string)) {
				t.Fatalf("profile value did not replace inherited environment: %v", env)
			}
		}
	}
}
