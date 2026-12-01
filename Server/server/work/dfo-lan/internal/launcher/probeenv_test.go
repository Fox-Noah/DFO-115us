package launcher

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Python delegates orchestration to Go. Check environment compatibility against
// the actual gateway config and bootstrap consumers.
func TestProbeEnvironmentTableMatchesTheGateway(t *testing.T) {
	consumers := map[string]bool{}
	for _, name := range []string{"config.go", "bootstrap.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join("..", "..", "cmd", "wireprobe", name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if field, ok := node.(*ast.Field); ok && field.Tag != nil {
				if tag, err := strconv.Unquote(field.Tag.Value); err == nil {
					consumers[reflect.StructTag(tag).Get("env")] = true
				}
			}
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "Getenv" {
				return true
			}
			if literal, ok := call.Args[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
				if variable, err := strconv.Unquote(literal.Value); err == nil {
					consumers[variable] = true
				}
			}
			return true
		})
	}
	seen := map[string]bool{}
	for _, rule := range probeEnvRules {
		if rule.Variable == "" || seen[rule.Variable] || !consumers[rule.Variable] {
			t.Errorf("environment rule %q is duplicate or has no gateway consumer", rule.Variable)
		}
		seen[rule.Variable] = true
	}
}

func TestProbeEnvironmentDecisions(t *testing.T) {
	module := t.TempDir()
	write := func(relative string) string {
		path := filepath.Join(module, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	// With nothing on disk only the three fixed variables are set: they are absolute paths
	// the gateway needs regardless, while the rest stay unset instead of pointing nowhere.
	env := ProbeEnvironment(module, nil)
	if len(env) != 3 {
		t.Errorf("with an empty tree, %d variables were set: %v", len(env), env)
	}
	for _, variable := range []string{"DFO_ATTUNEMENT_REWARDS", "DFO_EQUIPMENT_JOURNAL_RULES", "DFO_EQUIPMENT_CREATE_COST"} {
		value, ok := env[variable]
		if !ok {
			t.Errorf("%s was not set", variable)
			continue
		}
		if !filepath.IsAbs(value) {
			t.Errorf("%s = %q, which is not absolute; the gateway's cwd is the package root", variable, value)
		}
	}

	// A default file that exists is used...
	wantDefault := write("configs/odyssey-currency.json")
	env = ProbeEnvironment(module, nil)
	if env["DFO_ODYSSEY_COIN_RULES"] != wantDefault {
		t.Errorf("coin rules = %q, want the default %q", env["DFO_ODYSSEY_COIN_RULES"], wantDefault)
	}

	// ...and an override that exists wins over it.
	wantOverride := write("configs/custom-currency.json")
	env = ProbeEnvironment(module, map[string]string{"DFO_ODYSSEY_COIN_RULES": wantOverride})
	if env["DFO_ODYSSEY_COIN_RULES"] != wantOverride {
		t.Errorf("coin rules = %q, want the override %q", env["DFO_ODYSSEY_COIN_RULES"], wantOverride)
	}

	// An override naming a file that does not exist must fall back, not be passed through.
	env = ProbeEnvironment(module, map[string]string{
		"DFO_ODYSSEY_COIN_RULES": filepath.Join(module, "configs", "absent.json"),
	})
	if env["DFO_ODYSSEY_COIN_RULES"] != wantDefault {
		t.Errorf("a missing override was honoured: %q", env["DFO_ODYSSEY_COIN_RULES"])
	}

	// The wear-rules rule keys off a file, not an environment variable.
	wantWear := write("configs/equipment-wear.full-candidate.json")
	env = ProbeEnvironment(module, nil)
	if env["DFO_EQUIPMENT_WEAR_RULES"] != wantWear {
		t.Errorf("wear rules = %q, want %q", env["DFO_EQUIPMENT_WEAR_RULES"], wantWear)
	}
}

// Folding the additions in must keep the KEY-unique, last-wins contract of the server
// environment, because the server reads the last value it sees.
func TestApplyProbeEnvironmentOverridesWithoutDuplicating(t *testing.T) {
	base := []string{"PATH=C:\\bin", "DFO_ODYSSEY_COIN_RULES=old", "NOT_A_PAIR"}
	merged := ApplyProbeEnvironment(base, map[string]string{"DFO_ODYSSEY_COIN_RULES": "new"})

	var values []string
	for _, entry := range merged {
		if name, value, found := cutEntry(entry); found && name == "DFO_ODYSSEY_COIN_RULES" {
			values = append(values, value)
		}
	}
	if len(values) != 1 || values[0] != "new" {
		t.Errorf("coin rules entries = %v, want exactly one with the new value", values)
	}
	if !strings.Contains(strings.Join(merged, "|"), "NOT_A_PAIR") {
		t.Error("a malformed entry was dropped")
	}
}
