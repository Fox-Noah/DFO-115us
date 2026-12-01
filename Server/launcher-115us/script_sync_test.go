package main

import (
	"strings"
	"testing"
)

type recordingProgress struct {
	stages  []string
	details []string
	lastSet int
}

func (r *recordingProgress) Stage(text string)  { r.stages = append(r.stages, text) }
func (r *recordingProgress) Set(v int)          { r.lastSet = v }
func (r *recordingProgress) Creep(int)          {}
func (r *recordingProgress) Log(string, ...any) {}
func (r *recordingProgress) Detail(text string) { r.details = append(r.details, text) }

func TestScriptSyncPercentMapsIntoGap(t *testing.T) {
	if got := scriptSyncPercent(-10); got != pctCleanEnd+1 {
		t.Fatalf("negative percent -> %d, want %d", got, pctCleanEnd+1)
	}
	if got := scriptSyncPercent(100); got >= pctStore || got <= pctCleanEnd {
		t.Fatalf("100%% -> %d, want between %d and %d", got, pctCleanEnd, pctStore)
	}
	prev := -1
	for p := 0; p <= 100; p += 5 {
		v := scriptSyncPercent(p)
		if v < prev {
			t.Fatalf("percent mapping not monotonic at %d: %d < %d", p, v, prev)
		}
		prev = v
	}
}

func TestConsumeScriptSyncEventsNoopComplete(t *testing.T) {
	body := strings.Join([]string{
		`{"kind":"manifest","entries":5650632,"scriptDir":"./script"}`,
		`PVF runtime loader noise`,
		`{"kind":"progress","stage":"scan","files":250000}`,
		`{"kind":"scan_done","scanned":5650632,"modified":0,"added":0,"touched":0,"missing":0}`,
		`{"kind":"complete","noop":true,"scanned":5650632,"modified":0,"added":0,"touched":0,"missing":0,"rebuilt":false,"elapsedMs":63000}`,
	}, "\n") + "\n"
	pr := &recordingProgress{}
	res, complete, syncErr, err := consumeScriptSyncEvents(strings.NewReader(body), pr)
	if err != nil || !complete || syncErr != "" {
		t.Fatalf("err=%v complete=%v syncErr=%q", err, complete, syncErr)
	}
	if !res.Noop || res.Rebuilt || res.Scanned != 5650632 {
		t.Fatalf("res=%+v", res)
	}
	if len(pr.stages) != 0 || len(pr.details) == 0 {
		t.Fatalf("progress not routed: stages=%v details=%v", pr.stages, pr.details)
	}
}

func TestConsumeScriptSyncEventsRebuildFlow(t *testing.T) {
	body := strings.Join([]string{
		`{"kind":"manifest","entries":5650632}`,
		`{"kind":"scan_done","scanned":5650632,"modified":3,"added":1,"touched":0,"missing":2}`,
		`{"kind":"progress","stage":"rebuild","percent":40}`,
		`{"kind":"progress","stage":"verify"}`,
		`{"kind":"complete","noop":false,"scanned":5650632,"modified":3,"added":1,"touched":0,"missing":2,"rebuilt":true,"skDatChanged":false,"pvfSha256":"ab","elapsedMs":120000}`,
	}, "\n") + "\n"
	pr := &recordingProgress{}
	res, complete, syncErr, err := consumeScriptSyncEvents(strings.NewReader(body), pr)
	if err != nil || !complete || syncErr != "" {
		t.Fatalf("err=%v complete=%v syncErr=%q", err, complete, syncErr)
	}
	if res.Noop || !res.Rebuilt || res.Modified != 3 || res.Added != 1 || res.Missing != 2 {
		t.Fatalf("res=%+v", res)
	}
	rebuildStages := 0
	for _, s := range pr.stages {
		if strings.Contains(s, "重建") {
			rebuildStages++
		}
	}
	if rebuildStages == 0 {
		t.Fatalf("rebuild stage missing: %v", pr.stages)
	}
	if pr.lastSet < pctCleanEnd || pr.lastSet >= pctStore {
		t.Fatalf("lastSet=%d out of sync gap [%d,%d)", pr.lastSet, pctCleanEnd, pctStore)
	}
}

func TestConsumeScriptSyncEventsError(t *testing.T) {
	body := `{"kind":"scan_done","scanned":10,"modified":1,"added":0,"touched":0,"missing":0}` + "\n" +
		`{"kind":"error","stage":"exception","message":"编译失败 xxx：string not in name pool: yyy"}` + "\n"
	res, complete, syncErr, err := consumeScriptSyncEvents(strings.NewReader(body), nil)
	if err != nil || complete {
		t.Fatalf("err=%v complete=%v", err, complete)
	}
	if !strings.Contains(syncErr, "编译失败") || res.Modified != 1 {
		t.Fatalf("syncErr=%q res=%+v", syncErr, res)
	}
}

func TestScriptSyncSkipsWhenUndeployed(t *testing.T) {
	dir := t.TempDir()
	p := paths{exeDir: dir, clientDir: dir, serverDir: dir}
	pr := &recordingProgress{}
	res, err := runScriptSync(p, nil, pr)
	if err != nil {
		t.Fatalf("undeployed sync must not block: %v", err)
	}
	if !res.Skipped || res.Noop || res.Rebuilt {
		t.Fatalf("res=%+v", res)
	}
}
