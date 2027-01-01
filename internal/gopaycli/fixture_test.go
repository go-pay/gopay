package gopaycli

import (
	"net/http"
	"strings"
	"testing"
)

// Start from the shipped help example. File contents stay synthetic and no
// environment profiles or state directories are read when preparing the call.
func exampleCall(t *testing.T, name string) *call {
	t.Helper()
	for _, cmd := range commands() {
		if cmd.name != name {
			continue
		}
		h := cmd.help()
		c := &call{command: cmd, plan: plan{Command: name, Provider: strings.Fields(name)[0], Environment: "production"}, body: h.Stdin, attachments: map[string][]byte{}}
		if err := c.parse(h.ExampleArgs[2:]); err != nil {
			t.Fatalf("example %s: %v", name, err)
		}
		if c.kind == verify {
			if len(c.body) == 0 {
				c.body = []byte("{}")
			}
			c.notice = []byte("{}")
		}
		return c
	}
	t.Fatal("unknown example", name)
	return nil
}

func executeFixture(t *testing.T, c *call, handler func(*http.Request) *http.Response) (evidence, error) {
	t.Helper()
	if err := c.prepare(c); err != nil {
		t.Fatalf("prepare %s: %v", c.name, err)
	}
	if c.execute == nil {
		t.Fatal("not an executable command", c.name)
	}
	calls := 0
	h := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if handler == nil || calls > 1 {
			t.Fatal("unexpected request", c.name)
		}
		return handler(r), nil
	})}
	result, err := c.execute(t.Context(), h)
	if handler != nil && calls != 1 {
		t.Error("expected one synthetic request", c.name, err)
	}
	return result, err
}

func expectNoEvidence(t *testing.T, c *call) {
	t.Helper()
	if v, err := executeFixture(t, c, nil); err == nil || v.Outcome != "" || v.Transaction != "" {
		t.Error("credential or receipt failure produced evidence", c.name)
	}
}
