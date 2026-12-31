package huifu

import "testing"

func TestWithholdPayBuildsFixedRequest(t *testing.T) {
	f := newResponseFixture(t)
	client := f.withGateway(t, WithholdPayPath, `{"resp_code":"00000000","huifu_id":"SHOP","req_date":"20261229","req_seq_id":"PAY","trans_amt":"1.20","hf_seq_id":"HF"}`, func(data map[string]any) {
		if data["user_huifu_id"] != "USER" || data["card_bind_id"] != "TOKEN" || data["trans_amt"] != "1.20" || data["withhold_type"] != "D0" {
			t.Fatalf("wrong withholding payment fields: %#v", data)
		}
	})
	response, err := client.WithholdPay(t.Context(), WithholdPayRequest{
		ReqDate: "20261229", ReqSeqId: "PAY", HuifuId: "SHOP", UserHuifuId: "USER", CardBindId: "TOKEN", TransAmt: "1.20", GoodsDesc: "图书", WithholdType: "D0", NotifyUrl: "https://merchant.invalid/pay",
		ExtendPayData: `{"goods_desc":"图书"}`, RiskCheckData: `{"ip_addr":"192.0.2.1"}`, TerminalDeviceData: `{"device_type":"4","device_ip":"192.0.2.1"}`,
	})
	if err != nil || response == nil || !response.IsAccepted() {
		t.Fatalf("withholding payment failed: %v", err)
	}
}

func TestValidateWithholdPayRejectsBadJSONAndIdentity(t *testing.T) {
	request := WithholdPayRequest{ReqDate: "20261229", ReqSeqId: "PAY", HuifuId: "SHOP", UserHuifuId: "USER", CardBindId: "TOKEN", TransAmt: "1.20", GoodsDesc: "图书", WithholdType: "D0", NotifyUrl: "https://merchant.invalid/pay", ExtendPayData: `{}`, RiskCheckData: `{}`, TerminalDeviceData: `{}`}
	if err := ValidateWithholdPayRequest(request); err != nil {
		t.Fatal(err)
	}
	formatted := request
	formatted.GoodsDesc = "Go 语言"
	formatted.ExtendPayData = "{\n  \"goods_desc\": \"图书\"\n}"
	if err := ValidateWithholdPayRequest(formatted); err != nil {
		t.Fatalf("formatted extension JSON rejected: %v", err)
	}
	for _, bad := range []func(*WithholdPayRequest){
		func(r *WithholdPayRequest) { r.GoodsDesc = " " },
		func(r *WithholdPayRequest) { r.GoodsDesc = "Go\t语言" },
		func(r *WithholdPayRequest) { r.GoodsDesc = "\xff" },
		func(r *WithholdPayRequest) { r.TransAmt = "1.201" },
		func(r *WithholdPayRequest) { r.NotifyUrl = "http://merchant.invalid/pay" },
		func(r *WithholdPayRequest) { r.ExtendPayData = `[]` },
		func(r *WithholdPayRequest) { r.UserHuifuId = "" },
	} {
		copyRequest := request
		bad(&copyRequest)
		if err := ValidateWithholdPayRequest(copyRequest); err == nil {
			t.Fatal("invalid withholding payment accepted")
		}
	}
}
