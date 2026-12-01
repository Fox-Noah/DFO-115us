package launcher

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dfolan/internal/adventureelite"
)

func TestDirectClientHostBindsInheritedWrapperWithoutChangingArgv(t *testing.T) {
	root := t.TempDir()
	host, dll := filepath.Join(root, "localization-host.exe"), filepath.Join(root, "localization.dll")
	for _, path := range []string{host, dll} {
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(clientWrapperEnvKey, host)
	t.Setenv(clientWrapperDLLEnvKey, dll)
	t.Setenv(adventureelite.EnvKey, "0")
	t.Setenv(probeFallbackEnvKey, "0")
	original, err := ParseHostClientArgv([]string{root, filepath.Join(root, "client.log"), "55", "interactive-ui", "breakpoints.txt", "3?127.0.0.1?7001?test"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := bindClientHostEnvironment(original, filepath.Join(root, "irrelevant.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Wrapper != host || got.WrapperDLL != dll || got.UIMode != original.UIMode || got.Seconds != original.Seconds || got.ClientDir != original.ClientDir || got.BreakpointsFile != original.BreakpointsFile || !reflect.DeepEqual(got.Args, original.Args) {
		t.Fatalf("mod binding changed positional contract: %+v", got)
	}
	if newChildEnv(got.Env).Get(clientWrapperEnvKey) != host {
		t.Fatal("lost effective child environment")
	}
}

func TestDirectClientHostRejectsInvalidModConfigurationBeforeStarting(t *testing.T) {
	for _, env := range [][]string{
		{clientWrapperEnvKey + "=missing"},
		{clientWrapperEnvKey + "=missing", clientWrapperDLLEnvKey + "=missing"},
		{clientWrapperEnvKey + "=missing", clientWrapperDLLEnvKey + "=missing", probeFallbackEnvKey + "=1"},
		{adventureelite.EnvKey + "=1"},
	} {
		if _, err := bindClientHostEnvironment(ClientHostOptions{Env: env}, filepath.Join(t.TempDir(), "test.exe")); err == nil {
			t.Fatal("invalid configuration accepted", env)
		}
	}
}

func TestDirectClientHostEliteUsesExecutablePackage(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "server", "work", "dfo-lan", "bin", "dfolauncher.exe")
	got, err := clientHostPackageRoot(executable)
	if err != nil || got != root {
		t.Fatal(got, err)
	}
	_, err = bindClientHostEnvironment(ClientHostOptions{Env: []string{adventureelite.EnvKey + "=1"}}, executable)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(root, "client-patchs", "adventure-elite", "dist", "AdventureElite.dll")) {
		t.Fatal("elite did not bind to executable package", err)
	}
}
