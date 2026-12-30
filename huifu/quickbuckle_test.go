package huifu

import (
	"testing"

	"github.com/go-pay/gopay"
)

func TestQuickbuckleValidators(t *testing.T) {
	onekey := OnekeyCardbindRequest{
		ReqSeqId: "REQ-ONEKEY", ReqDate: "20261229", HuifuId: "SHOP", OutCustId: "USER",
		BankId: "102", CardName: "测试用户", CertId: "110101199001010000", CertType: "01", CardMp: "13800000000", DcType: "D",
		AsyncReturnUrl: "https://merchant.invalid/bind",
	}
	withhold := WithholdApplyRequest{
		ReqSeqId: "REQ-WITHHOLD", ReqDate: "20261229", HuifuId: "SHOP", ReturnUrl: "https://merchant.invalid/return",
		OutCustId: "USER", OrderId: "ORDER", OrderDate: "20261229", CardId: "6222000000000000", CardName: "测试用户",
		CertType: "01", CertId: "110101199001010000", CardMp: "13800000000", CertValidityType: "1", CertBeginDate: "20200101", DcType: "D",
	}
	page := WithholdPageGetRequest{ReqSeqId: "REQ-PAGE", ReqDate: "20261229", HuifuId: "SHOP", OrderId: "ORDER", OrderDate: "20261229"}
	query := WithholdQueryRequest{ReqSeqId: "REQ-QUERY", ReqDate: "20261229", HuifuId: "SHOP", OutCustId: "USER", OrderId: "ORDER", OrderDate: "20261229"}
	cardInfo := BindCardinfoQueryRequest{ReqSeqId: "REQ-INFO", ReqDate: "20261229", HuifuId: "SHOP", ProductId: "PRODUCT", CardName: "测试用户", CertType: "01", CertNo: "110101199001010000", CardMobile: "13800000000", NotifyUrl: "https://merchant.invalid/card"}
	bank := BankQueryRequest{ReqSeqId: "REQ-BANK", ReqDate: "20261229", HuifuId: "SHOP", BizType: "QUICK_PAY", DcType: "D"}
	unbind := QuickbuckleUnbindRequest{ReqSeqId: "REQ-UNBIND", ReqDate: "20261229", HuifuId: "SHOP", OutCustId: "USER", TokenNo: "TOKEN"}
	userQuery := QuickbuckleQueryRequest{ReqSeqId: "REQ-USER", ReqDate: "20261229", HuifuId: "SHOP", OutCustId: "USER"}
	apply := QuickbuckleApplyRequest{ReqSeqId: "REQ-APPLY", ReqDate: "20261229", HuifuId: "SHOP", OutCustId: "USER", CardNo: "6222000000000000", CardName: "测试用户", CertNo: "110101199001010000", CertValidityType: "1", CertBeginDate: "20200101", MobileNo: "13800000000"}
	confirm := QuickbuckleConfirmRequest{ReqSeqId: "REQ-CONFIRM", ReqDate: "20261229", HuifuId: "SHOP", OrgReqSeqId: "REQ-APPLY", OrgReqDate: "20261229", VerifyCode: "123456"}

	checks := []struct {
		name string
		ok   func() error
		bad  func()
	}{
		{"one-key card binding", func() error { return ValidateOnekeyCardbindRequest(onekey) }, func() { onekey.CardMp = "" }},
		{"withhold binding", func() error { return ValidateWithholdApplyRequest(withhold) }, func() { withhold.OrderDate = "20260230" }},
		{"withhold page", func() error { return ValidateWithholdPageGetRequest(page) }, func() { page.OrderId = "" }},
		{"withhold query", func() error { return ValidateWithholdQueryRequest(query) }, func() { query.OutCustId = "" }},
		{"card information query", func() error { return ValidateBindCardinfoQueryRequest(cardInfo) }, func() { cardInfo.NotifyUrl = "http://merchant.invalid/card" }},
		{"bank query", func() error { return ValidateBankQueryRequest(bank) }, func() { bank.DcType = "" }},
		{"unbind", func() error { return ValidateQuickbuckleUnbindRequest(unbind) }, func() { unbind.TokenNo = "" }},
		{"binding query", func() error { return ValidateQuickbuckleQueryRequest(userQuery) }, func() { userQuery.OutCustId = "" }},
		{"v3 binding application", func() error { return ValidateQuickbuckleApplyRequest(apply) }, func() { apply.MobileNo = "" }},
		{"v3 binding confirmation", func() error { return ValidateQuickbuckleConfirmRequest(confirm) }, func() { confirm.OrgReqDate = "" }},
	}
	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.ok(); err != nil {
				t.Fatalf("valid request rejected: %v", err)
			}
			tc.bad()
			if err := tc.ok(); err == nil {
				t.Fatal("invalid request accepted")
			}
		})
	}
}

func TestValidateQuickbuckleRequestUsesFixedRoutes(t *testing.T) {
	base := func() gopay.BodyMap {
		return gopay.BodyMap{"huifu_id": "SHOP", "req_date": "20261229", "req_seq_id": "REQ"}
	}
	requests := map[string]gopay.BodyMap{
		OnekeyCardbindPath:     base().Set("out_cust_id", "USER").Set("bank_id", "102").Set("card_name", "NAME").Set("cert_id", "CERT").Set("cert_type", "01").Set("card_mp", "13800000000").Set("dc_type", "D"),
		WithholdApplyPath:      base().Set("return_url", "https://merchant.invalid/return").Set("out_cust_id", "USER").Set("order_id", "ORDER").Set("order_date", "20261229").Set("card_id", "CARD").Set("card_name", "NAME").Set("cert_type", "01").Set("cert_id", "CERT").Set("card_mp", "13800000000").Set("cert_validity_type", "1").Set("cert_begin_date", "20200101").Set("dc_type", "D"),
		WithholdPageGetPath:    base().Set("order_id", "ORDER").Set("order_date", "20261229"),
		WithholdQueryPath:      base().Set("out_cust_id", "USER").Set("order_id", "ORDER").Set("order_date", "20261229"),
		BindCardinfoQueryPath:  base().Set("product_id", "PRODUCT").Set("card_name", "NAME").Set("cert_type", "01").Set("cert_no", "CERT").Set("card_mobile", "13800000000").Set("notify_url", "https://merchant.invalid/card"),
		BankQueryPath:          base().Set("biz_type", "QUICK_PAY").Set("dc_type", "D"),
		QuickbuckleUnbindPath:  base().Set("out_cust_id", "USER").Set("token_no", "TOKEN"),
		QuickbuckleQueryPath:   base().Set("out_cust_id", "USER"),
		QuickbuckleApplyPath:   base().Set("out_cust_id", "USER").Set("card_no", "CARD").Set("card_name", "NAME").Set("cert_no", "CERT").Set("cert_validity_type", "1").Set("cert_begin_date", "20200101").Set("mobile_no", "13800000000"),
		QuickbuckleConfirmPath: base().Set("org_req_seq_id", "REQ-APPLY").Set("org_req_date", "20261229").Set("verify_code", "123456"),
	}
	for path, request := range requests {
		if err := ValidateQuickbuckleRequest(path, request); err != nil {
			t.Errorf("fixed route %q rejected shared request: %v", path, err)
		}
	}
	if err := ValidateQuickbuckleRequest("/v2/unknown", requests[QuickbuckleQueryPath]); err == nil {
		t.Fatal("unknown route accepted")
	}
	request := requests[QuickbuckleQueryPath]
	request["sign"] = "provided-by-user"
	if err := ValidateQuickbuckleRequest(QuickbuckleQueryPath, request); err == nil {
		t.Fatal("envelope field accepted")
	}
}

func TestQuickbuckleMethodsUseOfficialRoutes(t *testing.T) {
	f := newResponseFixture(t)
	common := func(seq string) string {
		return `{"resp_code":"00000000","huifu_id":"SHOP","req_date":"20261229","req_seq_id":"` + seq + `"}`
	}
	tests := []struct {
		name string
		path string
		call func(*Client) error
	}{
		{
			name: "onekey cardbind", path: OnekeyCardbindPath,
			call: func(c *Client) error {
				_, err := c.OnekeyCardbind(t.Context(), OnekeyCardbindRequest{ReqSeqId: "ONE", ReqDate: "20261229", HuifuId: "SHOP", OutCustId: "USER", BankId: "102", CardName: "NAME", CertId: "CERT", CertType: "01", CardMp: "13800000000", DcType: "D"})
				return err
			},
		},
		{
			name: "withhold apply", path: WithholdApplyPath,
			call: func(c *Client) error {
				_, err := c.WithholdApply(t.Context(), WithholdApplyRequest{ReqSeqId: "WITHHOLD", ReqDate: "20261229", HuifuId: "SHOP", ReturnUrl: "https://merchant.invalid/return", OutCustId: "USER", OrderId: "ORDER", OrderDate: "20261229", CardId: "CARD", CardName: "NAME", CertType: "01", CertId: "CERT", CardMp: "13800000000", CertValidityType: "1", CertBeginDate: "20200101", DcType: "D"})
				return err
			},
		},
		{
			name: "withhold page", path: WithholdPageGetPath,
			call: func(c *Client) error {
				_, err := c.WithholdPageGet(t.Context(), WithholdPageGetRequest{ReqSeqId: "PAGE", ReqDate: "20261229", HuifuId: "SHOP", OrderId: "ORDER", OrderDate: "20261229"})
				return err
			},
		},
		{
			name: "withhold query", path: WithholdQueryPath,
			call: func(c *Client) error {
				_, err := c.WithholdQuery(t.Context(), WithholdQueryRequest{ReqSeqId: "WQUERY", ReqDate: "20261229", HuifuId: "SHOP", OutCustId: "USER", OrderId: "ORDER", OrderDate: "20261229"})
				return err
			},
		},
		{
			name: "card information query", path: BindCardinfoQueryPath,
			call: func(c *Client) error {
				_, err := c.BindCardinfoQuery(t.Context(), BindCardinfoQueryRequest{ReqSeqId: "INFO", ReqDate: "20261229", HuifuId: "SHOP", ProductId: "PRODUCT", CardName: "NAME", CertType: "01", CertNo: "CERT", CardMobile: "13800000000", NotifyUrl: "https://merchant.invalid/card"})
				return err
			},
		},
		{
			name: "bank query", path: BankQueryPath,
			call: func(c *Client) error {
				_, err := c.BankQuery(t.Context(), BankQueryRequest{ReqSeqId: "BANK", ReqDate: "20261229", HuifuId: "SHOP", BizType: "QUICK_PAY", DcType: "D"})
				return err
			},
		},
		{
			name: "unbind", path: QuickbuckleUnbindPath,
			call: func(c *Client) error {
				_, err := c.QuickbuckleUnbind(t.Context(), QuickbuckleUnbindRequest{ReqSeqId: "UNBIND", ReqDate: "20261229", HuifuId: "SHOP", OutCustId: "USER", TokenNo: "TOKEN"})
				return err
			},
		},
		{
			name: "binding query", path: QuickbuckleQueryPath,
			call: func(c *Client) error {
				_, err := c.QuickbuckleQuery(t.Context(), QuickbuckleQueryRequest{ReqSeqId: "QUERY", ReqDate: "20261229", HuifuId: "SHOP", OutCustId: "USER"})
				return err
			},
		},
		{
			name: "v3 apply", path: QuickbuckleApplyPath,
			call: func(c *Client) error {
				_, err := c.QuickbuckleApply(t.Context(), QuickbuckleApplyRequest{ReqSeqId: "APPLY", ReqDate: "20261229", HuifuId: "SHOP", OutCustId: "USER", CardNo: "CARD", CardName: "NAME", CertNo: "CERT", CertValidityType: "1", CertBeginDate: "20200101", MobileNo: "13800000000"})
				return err
			},
		},
		{
			name: "v3 confirm", path: QuickbuckleConfirmPath,
			call: func(c *Client) error {
				_, err := c.QuickbuckleConfirm(t.Context(), QuickbuckleConfirmRequest{ReqSeqId: "CONFIRM", ReqDate: "20261229", HuifuId: "SHOP", OrgReqSeqId: "APPLY", OrgReqDate: "20261229", VerifyCode: "123456"})
				return err
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			seq := "REQ"
			if tc.name == "onekey cardbind" {
				seq = "ONE"
			}
			if tc.name == "withhold apply" {
				seq = "WITHHOLD"
			}
			if tc.name == "withhold page" {
				seq = "PAGE"
			}
			if tc.name == "withhold query" {
				seq = "WQUERY"
			}
			if tc.name == "card information query" {
				seq = "INFO"
			}
			if tc.name == "bank query" {
				seq = "BANK"
			}
			if tc.name == "unbind" {
				seq = "UNBIND"
			}
			if tc.name == "binding query" {
				seq = "QUERY"
			}
			if tc.name == "v3 apply" {
				seq = "APPLY"
			}
			if tc.name == "v3 confirm" {
				seq = "CONFIRM"
			}
			client := f.withGateway(t, tc.path, common(seq), nil)
			if err := tc.call(client); err != nil {
				t.Fatal(err)
			}
		})
	}
}
