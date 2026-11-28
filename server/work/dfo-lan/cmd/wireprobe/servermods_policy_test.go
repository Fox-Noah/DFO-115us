package main

import (
	"io"
	"testing"
)

func TestServerModsRequireExplicitLoadOptIn(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		env  string
		want bool
	}{
		{name: "default"},
		{name: "normal-profile", env: "0"},
		{name: "explicit-env", env: "1", want: true},
		{name: "explicit-cli", args: []string{"-server-mods=true"}, want: true},
		{name: "cli-overrides-env", args: []string{"-server-mods=false"}, env: "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := loadConfig(tc.args, func(key string) string {
				if key == "DFO_SERVER_MODS" {
					return tc.env
				}
				return ""
			}, io.Discard)
			if err != nil || cfg.ServerMods != tc.want {
				t.Fatalf("server mods=%v want=%v err=%v", cfg.ServerMods, tc.want, err)
			}
		})
	}
}
