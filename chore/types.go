package chore

// Severity ranks a finding. Blockers fail the gate (exit 1); warnings fail
// only under --strict; info findings never fail on their own.
type Severity int

const (
	Info Severity = iota
	Warning
	Blocker
)

func (s Severity) String() string {
	switch s {
	case Blocker:
		return "blocker"
	case Warning:
		return "warning"
	default:
		return "info"
	}
}

// Format names the task-definition dialect chorewright parsed.
type Format string

const (
	FormatMake Format = "make"
	FormatJust Format = "just"
	FormatNPM  Format = "npm"
)

// Task is one target/recipe/script in the graph. Deps are the names it depends
// on (Make prerequisites, just dependencies, or npm run-invocations). Recipe is
// the normalized command body used to spot duplicate recipes (CW003).
type Task struct {
	Name   string
	Line   int      // 1-based line where the task is defined
	Deps   []string // edges: names this task depends on / invokes
	Recipe string   // normalized recipe body (for duplicate detection)
}

// Graph is the parsed task-dependency graph for a single file.
type Graph struct {
	Format Format
	File   string
	Tasks  map[string]*Task
	Order  []string // task names in file order, for stable output
}

// Finding is one structural problem chorewright reported.
type Finding struct {
	RuleID  string
	Sev     Severity
	File    string
	Line    int
	Message string
	Hint    string
}

// HasBlocker reports whether any finding is a blocker.
func HasBlocker(findings []Finding) bool {
	for _, f := range findings {
		if f.Sev == Blocker {
			return true
		}
	}
	return false
}
