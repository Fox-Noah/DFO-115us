package main

import (
	"strings"
	"testing"
)

func TestServerDataRefreshReceipt(t *testing.T) {
	body := "PVF runtime loader\n" + `{"kind":"progress","stage":"读取本包PVF"}` + "\n" + `{"kind":"complete","result":{"mode":"pvf-reloaded","message":"当前PVF已加载","generation":"current","registered":9,"changed":1,"removed":2,"reused":8,"parsed":1}}` + "\n"
	var stages []string
	result, err := readServerDataRefresh(strings.NewReader(body), func(stage string) { stages = append(stages, stage) }, nil)
	if err != nil || result.Mode != "pvf-reloaded" || result.Changed != 1 || result.Removed != 2 || result.Reused != 8 || len(stages) != 1 || stages[0] != "读取本包PVF" {
		t.Fatalf("result=%+v stages=%v err=%v", result, stages, err)
	}
}

func TestServerDataRefreshFailureAndIncomplete(t *testing.T) {
	for _, body := range []string{`{"kind":"error","error":"PVF条目解析失败"}`, `{"kind":"progress","stage":"读取中"}`, "generated equipment.json", "{invalid"} {
		_, err := readServerDataRefresh(strings.NewReader(body), nil, nil)
		if err == nil {
			t.Fatalf("incomplete/error body treated as success: %s", body)
		}
		if strings.Contains(body, "解析失败") && !strings.Contains(err.Error(), "解析失败") {
			t.Fatal(err)
		}
	}
}
