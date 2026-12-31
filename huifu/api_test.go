package huifu

import (
	"context"
	"errors"
	"testing"
)

func TestBusiOpen(t *testing.T) {
	f := newResponseFixture(t)
	const card = `{"card_type":"1","card_no":"FIXTURE"}`
	req := BusiOpenRequest{ReqDate: "20261201", ReqSeqId: "OPEN01", HuifuId: "USER", UpperHuifuId: "PARENT", ExtendInfos: map[string]any{"card_info": card}}
	gateway := func(reply string) *Client {
		return f.withGateway(t, "/v2/user/busi/open", reply, func(d map[string]any) {
			if d["req_date"] != req.ReqDate || d["req_seq_id"] != req.ReqSeqId || d["huifu_id"] != "USER" || d["upper_huifu_id"] != "PARENT" || d["card_info"] != card || d["card_no"] != nil || d["extend_infos"] != nil {
				t.Fatal("unexpected user identity or card fields")
			}
		})
	}
	c := gateway(`{"huifu_id":"USER","req_seq_id":"OPEN01","resp_code":"00000000","token_no":"TOKEN"}`)
	r, err := c.BusiOpen(t.Context(), req)
	if err != nil || !r.IsAccepted() || r.DataString("token_no") != "TOKEN" {
		t.Fatalf("open response: %v", err)
	}
	for _, reply := range []string{`{"huifu_id":"PARENT","resp_code":"00000000"}`, `{"req_seq_id":"OTHER","resp_code":"00000000"}`} {
		if r, err := gateway(reply).BusiOpen(t.Context(), req); r != nil || err == nil {
			t.Fatal("accepted another user or request")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r, err := c.BusiOpen(ctx, req); r != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost")
	}
	req.ExtendInfos["huifu_id"] = "OTHER"
	if r, err := c.BusiOpen(t.Context(), req); r != nil || err == nil {
		t.Fatal("allowed identity replacement")
	}
}
