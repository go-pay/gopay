package gopaycli

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/huifu"
	"github.com/go-pay/gopay/internal/paywire"
)

func prepareHuifuQuickbuckle(c *call) error {
	if err := c.huifuIdentity(); err != nil {
		return err
	}
	if len(c.body) == 0 {
		return invalid("a private JSON request file is required")
	}
	path := map[string]string{
		"huifu card-bind":           huifu.QuickbuckleApplyPath,
		"huifu card-confirm":        huifu.QuickbuckleConfirmPath,
		"huifu card-query":          huifu.QuickbuckleQueryPath,
		"huifu card-unbind":         huifu.QuickbuckleUnbindPath,
		"huifu withhold-bind":       huifu.WithholdApplyPath,
		"huifu withhold-page":       huifu.WithholdPageGetPath,
		"huifu withhold-query":      huifu.WithholdQueryPath,
		"huifu bind-cardinfo-query": huifu.BindCardinfoQueryPath,
		"huifu bank-query":          huifu.BankQueryPath,
	}[c.name]
	if path == "" {
		return invalid("unsupported Huifu quickbuckle command")
	}
	var fields map[string]any
	if err := paywire.DecodeObject(c.body, requestLimit, &fields); err != nil {
		return invalid("expected one private JSON request object")
	}
	bm := gopay.BodyMap(fields)
	if err := huifu.ValidateQuickbuckleRequest(path, bm); err != nil {
		return invalid("invalid Huifu quickbuckle request")
	}
	if bm.GetString("huifu_id") != c.merchant {
		return invalid("Huifu merchant mismatch")
	}
	if path == huifu.WithholdPageGetPath && c.args["launch-file"] == "" {
		return invalid("withhold page requires --launch-file")
	}
	c.Reference = bm.GetString("req_seq_id")
	c.scope = "binding"
	if original := bm.GetString("org_req_seq_id"); original != "" {
		c.related = []reference{{scope: "binding", id: original}}
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		cfg, err := c.huifuConfig(h)
		if err != nil {
			return evidence{}, err
		}
		client, err := huifu.NewClient(cfg)
		if err != nil {
			return evidence{}, err
		}
		response, err := client.Execute(ctx, path, bm)
		if err != nil {
			return evidence{}, err
		}
		return c.huifuQuickbuckleEvidence(bm, response.Data)
	}
	return nil
}

func (c *call) huifuQuickbuckleEvidence(request gopay.BodyMap, data map[string]any) (evidence, error) {
	field := func(name string) string {
		value := data[name]
		switch v := value.(type) {
		case string:
			return v
		case json.Number:
			return v.String()
		default:
			return ""
		}
	}
	if field("huifu_id") != c.merchant {
		return evidence{}, invalid("Huifu response merchant mismatch")
	}
	for _, key := range []string{"req_date", "req_seq_id"} {
		if value := field(key); value != "" && value != request.GetString(key) {
			return evidence{}, invalid("Huifu response request mismatch")
		}
	}
	code := field("resp_code")
	if code == "" {
		return evidence{}, invalid("Huifu response code missing")
	}
	ev := evidence{ReturnCode: code, Status: field("trans_stat"), Transaction: field("hf_seq_id")}
	if c.kind == query {
		ev.Outcome = "observed"
	} else if code == "00000000" || code == "00000" || code == "00000100" {
		ev.Outcome = "accepted"
	} else {
		ev.Outcome = "failed"
	}
	for _, name := range []string{"url", "redirect_url", "cashier_url", "front_url", "bind_url"} {
		if value := field(name); value != "" {
			if ev.launch == nil {
				ev.launch = make(map[string]string)
			}
			ev.launch[name] = value
		}
	}
	return ev, nil
}
