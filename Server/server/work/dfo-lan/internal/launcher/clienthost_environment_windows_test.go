//go:build windows

package launcher

import (
	"os"
	"path/filepath"
	"testing"

	"dfolan/internal/adventureelite"
)

func TestDirectClientHostBindsElitePluginWithoutLoadingIt(t *testing.T) {
	root := t.TempDir()
	dll := filepath.Join(root, "client-patchs", "adventure-elite", "dist", "AdventureElite.dll")
	if err := os.MkdirAll(filepath.Dir(dll), 0700); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(eliteTestDLL(t, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dll, fixture, 0600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "server", "work", "dfo-lan", "bin", "dfolauncher.exe")
	got, err := bindClientHostEnvironment(ClientHostOptions{UIMode: "interactive-ui", Env: []string{adventureelite.EnvKey + "=1"}}, executable)
	if err != nil || got.AdventureEliteDLL != dll || got.UIMode != "interactive-ui" {
		t.Fatal(got.AdventureEliteDLL, err)
	}
	if _, err := bindClientHostEnvironment(ClientHostOptions{Env: []string{adventureelite.EnvKey + "=1", probeFallbackEnvKey + "=1"}}, executable); err == nil {
		t.Fatal("elite force-probe conflict accepted")
	}
}
