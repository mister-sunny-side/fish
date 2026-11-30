package pathconfig

import (
	"encoding/json"
	"regexp"
	"testing"
)

type config struct {
	Settings map[string]any `json:"settings"`
	Rules    []struct {
		Patterns   []string       `json:"patterns"`
		Properties map[string]any `json:"properties"`
	} `json:"rules"`
}

func load(t *testing.T) config {
	t.Helper()
	var c config
	if err := json.Unmarshal(IOSv1, &c); err != nil {
		t.Fatalf("ios_v1.json is not valid JSON: %v", err)
	}
	return c
}

func TestIOSv1IsWellFormed(t *testing.T) {
	c := load(t)
	if c.Settings == nil {
		t.Error(`missing "settings" object`)
	}
	if len(c.Rules) == 0 {
		t.Fatal("no rules")
	}
	for i, r := range c.Rules {
		if len(r.Patterns) == 0 {
			t.Errorf("rule %d has no patterns", i)
		}
		if len(r.Properties) == 0 {
			t.Errorf("rule %d has no properties", i)
		}
		for _, p := range r.Patterns {
			if _, err := regexp.Compile(p); err != nil {
				t.Errorf("rule %d pattern %q does not compile: %v", i, p, err)
			}
		}
	}
}

// context mirrors how Hotwire Native resolves a property: every rule whose
// pattern matches is applied in order, so later rules win.
func context(c config, path string) string {
	ctx := "default"
	for _, r := range c.Rules {
		for _, p := range r.Patterns {
			if regexp.MustCompile(p).MatchString(path) {
				if v, ok := r.Properties["context"].(string); ok {
					ctx = v
				}
				break
			}
		}
	}
	return ctx
}

func TestSubmitIsModalAndEverythingElseIsNot(t *testing.T) {
	c := load(t)
	tests := map[string]string{
		"/submit":    "modal",
		"/":          "default",
		"/newest":    "default",
		"/stories/1": "default",
	}
	for path, want := range tests {
		if got := context(c, path); got != want {
			t.Errorf("context(%q) = %q, want %q", path, got, want)
		}
	}
}
