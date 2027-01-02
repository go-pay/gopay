package paytest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
)

func TestQueryHelpersCoverage(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "https://provider.invalid/query", nil)
	if err != nil {
		t.Fatal(err)
	}
	reply := Reply(req, "body")
	if reply.StatusCode != http.StatusOK || reply.Request != req {
		t.Fatalf("unexpected reply: %#v", reply)
	}
	if body, err := io.ReadAll(reply.Body); err != nil || string(body) != "body" {
		t.Fatalf("unexpected body: %q %v", body, err)
	}
	transportReply := transport(func(got *http.Request) (*http.Response, error) {
		if got != req {
			t.Fatal("transport received a different request")
		}
		return reply, nil
	})
	if got, err := transportReply.RoundTrip(req); err != nil || got != reply {
		t.Fatalf("unexpected transport reply: %#v %v", got, err)
	}

	original := Query{Merchant: "M", Order: "O", Transaction: "TX", Amount: "1.23", Status: "SUCCESS"}
	contract := Contract{
		Original:    original,
		Pending:     "PENDING",
		Failed:      "FAILED",
		OtherAmount: "1.24",
		Respond:     queryCoverageRespond,
		Lookup:      queryCoverageLookup,
	}
	RunQuery(t, contract)
}

type queryCoverageEnvelope struct {
	Query     Query `json:"query"`
	OmitSign  bool  `json:"omitSign"`
	BadSign   bool  `json:"badSign"`
	Duplicate bool  `json:"duplicate"`
	Alter     bool  `json:"alter"`
}

func queryCoverageRespond(_ *testing.T, req *http.Request, in Case) *http.Response {
	body, _ := json.Marshal(queryCoverageEnvelope{
		Query:     in.Query,
		OmitSign:  in.OmitSign,
		BadSign:   in.BadSign,
		Duplicate: in.Duplicate,
		Alter:     in.AlterAmount,
	})
	return Reply(req, string(body))
}

func queryCoverageLookup(ctx context.Context, client *http.Client) (*Query, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://provider.invalid/query", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil, err
		}
		return nil, errors.Join(paywire.ErrTransport, errors.New("transport failed"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("provider response was not successful")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if err != nil {
		return nil, errors.New("provider body read failed")
	}
	if len(body) > 4<<20 {
		return nil, paywire.ErrTooLarge
	}
	var envelope queryCoverageEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, errors.New("invalid provider response")
	}
	if envelope.OmitSign || envelope.BadSign || envelope.Duplicate || envelope.Alter || envelope.Query.Merchant != "M" || envelope.Query.Order != "O" || envelope.Query.Transaction != "TX" || envelope.Query.Amount != "1.23" {
		return nil, errors.New("unconfirmed provider response")
	}
	if envelope.Query.Status != "SUCCESS" && envelope.Query.Status != "PENDING" && envelope.Query.Status != "FAILED" {
		return nil, errors.New("unknown provider status")
	}
	return &envelope.Query, nil
}
