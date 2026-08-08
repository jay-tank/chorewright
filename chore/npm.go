package chore

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// npmInvokeRe matches a script invocation inside a script body:
//
//	npm run X · npm run-script X · yarn run X · pnpm run X   (explicit)
//	yarn X · pnpm X                                          (bare)
//
// Capture 1 is the tool+form, capture 2 is the target script name.
var npmInvokeRe = regexp.MustCompile(`\b(npm run-script|npm run|yarn run|pnpm run|yarn|pnpm)\s+([A-Za-z0-9:_.\-]+)`)

// npmBuiltins are bare `yarn X`/`pnpm X` subcommands that are not script
// invocations, so a bare form naming one is never treated as an edge/CW002.
var npmBuiltins = map[string]bool{
	"install": true, "add": true, "remove": true, "up": true, "upgrade": true,
	"why": true, "info": true, "init": true, "dlx": true, "exec": true,
	"create": true, "link": true, "unlink": true, "publish": true, "pack": true,
	"audit": true, "outdated": true, "store": true, "config": true, "global": true,
}

func parseNPM(path, content string) (*Graph, error) {
	var doc struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal([]byte(content), &doc); err != nil {
		return nil, err
	}
	g := newGraph(FormatNPM, path)

	// Locate each script's line by finding its key in the raw JSON.
	lines := strings.Split(content, "\n")
	scriptLine := func(name string) int {
		needle := `"` + name + `"`
		inScripts := false
		for i, ln := range lines {
			if strings.Contains(ln, `"scripts"`) {
				inScripts = true
			}
			if inScripts && strings.Contains(ln, needle) {
				return i + 1
			}
		}
		return 1
	}

	defined := map[string]bool{}
	for name := range doc.Scripts {
		defined[name] = true
	}

	type inv struct {
		target      string
		explicitRun bool
	}
	invocations := func(body string) []inv {
		var out []inv
		for _, m := range npmInvokeRe.FindAllStringSubmatch(body, -1) {
			form, target := m[1], m[2]
			explicit := strings.Contains(form, "run")
			if !explicit && npmBuiltins[target] {
				continue
			}
			out = append(out, inv{target: target, explicitRun: explicit})
		}
		return out
	}

	for name, body := range doc.Scripts {
		t := &Task{Name: name, Line: scriptLine(name), Recipe: strings.TrimSpace(body)}
		seen := map[string]bool{}
		for _, iv := range invocations(body) {
			if iv.target == name || seen[iv.target] {
				continue
			}
			// An edge is any invocation of a defined script; an explicit-run
			// invocation of an undefined script is kept so CW002 can flag it.
			if defined[iv.target] || iv.explicitRun {
				t.Deps = append(t.Deps, iv.target)
				seen[iv.target] = true
			}
		}
		g.add(t)
	}

	// json maps are unordered; sort tasks by line for stable output.
	sort.SliceStable(g.Order, func(i, j int) bool {
		return g.Tasks[g.Order[i]].Line < g.Tasks[g.Order[j]].Line
	})
	return g, nil
}
