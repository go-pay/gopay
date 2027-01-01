package paytest

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

type fixtureReporter struct {
	testing.TB
	fatal []any
}

func (r *fixtureReporter) Fatal(args ...any) { r.fatal = args }

func TestQueryTemplateErrors(t *testing.T) {
	c := Contract{
		Original: Query{Merchant: "M", Order: "O", Transaction: "TX", Amount: "1.23", Status: "SUCCESS"},
		Pending:  "PENDING", Failed: "FAILED", OtherAmount: "1.23",
		Lookup: queryCoverageLookup, Respond: queryCoverageRespond,
	}
	r := &fixtureReporter{TB: t}
	requireNoError(r, c.validate())
	if len(r.fatal) != 1 || r.fatal[0].(error).Error() != "incomplete query template" {
		t.Fatal("indistinguishable amount did not stop the fixture")
	}
}

func TestQueryHarnessRejectsFaultyAdapters(t *testing.T) {
	c := Contract{
		Original: Query{Merchant: "M", Order: "O", Transaction: "TX", Amount: "1.23", Status: "SUCCESS"},
		Pending:  "PENDING", Failed: "FAILED", OtherAmount: "1.24",
		Lookup: queryCoverageLookup, Respond: queryCoverageRespond,
	}
	trials := map[string]scenario{}
	for _, s := range scenarios(c) {
		trials[s.name] = s
	}
	for _, tc := range []struct {
		scenario, fault, message string
	}{
		{"success", "retry", "dispatched 2 times"},
		{"success", "no dispatch", "dispatched 0 times"},
		{"success", "wrong amount", "valid signed result lost"},
		{"wrong merchant", "ignore error", "unconfirmed order"},
		{"invalid signature", "return data", "unconfirmed order"},
		{"transport error", "leak", "error included gateway data"},
		{"redirect", "leak location", "error included gateway data"},
		{"oversized", "generic", "missing response size limit"},
		{"transport error", "generic", "missing transport error classification"},
		{"timeout", "generic", "timeout not propagated"},
		{"canceled", "generic", "cancellation not propagated"},
	} {
		t.Run(tc.scenario+"/"+tc.fault, func(t *testing.T) {
			faulty := c
			faulty.Lookup = func(ctx context.Context, h *http.Client) (*Query, error) {
				if tc.fault == "no dispatch" {
					return &c.Original, nil
				}
				result, err := c.Lookup(ctx, h)
				switch tc.fault {
				case "retry":
					return c.Lookup(ctx, h)
				case "wrong amount":
					result.Amount = c.OtherAmount
					return result, err
				case "ignore error":
					return nil, nil
				case "return data":
					return &c.Original, err
				case "leak":
					return nil, errors.New("private-network-description")
				case "leak location":
					return nil, errors.New("redirect.invalid")
				}
				return nil, errors.New("generic")
			}
			if err := runQueryCase(t, faulty, trials[tc.scenario]); err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("missing diagnostic %q: %v", tc.message, err)
			}
		})
	}
}
