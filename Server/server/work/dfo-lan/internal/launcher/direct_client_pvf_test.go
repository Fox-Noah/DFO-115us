package launcher

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLaunchDirectClientPVFDoesNotPrepareInner(t *testing.T) {
	root := buildLaunchTree(t)
	module := filepath.Join(root, "server", "work", "dfo-lan")
	profile := filepath.Join(module, "configs", "pvf-default.json")
	if err := os.WriteFile(profile, []byte(`{"binary":"bin/wireprobe-pvf.exe","environment":{"DFO_PVF_CATALOGS":"items","DFO_PVF_ARCHIVE":"client:Script.pvf"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	buildDir := filepath.Join(root, "server", "work", "client-build")
	if err := os.Remove(filepath.Join(buildDir, "Script.inner.pvf")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(buildDir, "Script.inner.manifest.json")); err != nil {
		t.Fatal(err)
	}
	for _, options := range []LaunchOptions{{Check: true}, {DryRun: true}, {ServerOnly: true}} {
		report, err := LaunchPlan(root, options)
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(root, "server", "client", "Script.pvf")
		if report.ProfileEnv["DFO_PVF_ARCHIVE"] != want || report.InnerPVF.Path != want || !report.InnerPVF.DirectClient || report.InnerPVF.NeedsBuild || report.InnerPVF.Checked {
			t.Fatal("direct client binding differs", report.InnerPVF, report.ProfileEnv)
		}
		if got := gatewayWorkingDirectory(module, report.InnerPVF); got != module {
			t.Fatal(got)
		}
	}
	files, err := os.ReadDir(buildDir)
	if err != nil || len(files) != 0 {
		t.Fatal("created inner archive output", files, err)
	}
	if err := os.Remove(filepath.Join(root, "server", "client", "sk.dat")); err != nil {
		t.Fatal(err)
	}
	if _, err := LaunchPlan(root, LaunchOptions{ServerOnly: true}); err == nil {
		t.Fatal("server direct profile did not require current key input")
	}
}
