package shouxinyi

import (
	"errors"
	"strings"
	"testing"
)

func TestValidatePay(t *testing.T) {
	cases := []func(*PayOrder){
		func(p *PayOrder) { p.RequestId = " " },
		func(p *PayOrder) { p.OrderAmount = "1.00" },
		func(p *PayOrder) { p.OrderCurrency = "USD" },
		func(p *PayOrder) { p.NotifyUrl = "http://shop.invalid" },
		func(p *PayOrder) { p.CallbackUrl = "https://user@shop.invalid" },
		func(p *PayOrder) { p.ClientIp = "127.0.0.1" },
		func(p *PayOrder) { p.ClientIp = "192.168.0.1" },
		func(p *PayOrder) { p.ClientIp = "invalid" },
		func(p *PayOrder) { p.Timeout = "1441" },
		func(p *PayOrder) { p.Timeout = "010" },
		func(p *PayOrder) { p.Timeout = "0" },
		func(p *PayOrder) { p.AuthCode = "CODE" },
		func(p *PayOrder) { p.PaymentModeCode = "OFFLINE-EXCLUSIVE_PRO" },
		func(p *PayOrder) { p.Remark = strings.Repeat("字", 301) },
		func(p *PayOrder) { p.ProductDetails = nil },
		func(p *PayOrder) { p.ProductDetails[0].Quantity = 0 },
		func(p *PayOrder) { p.ProductDetails[0].Name = "" },
		func(p *PayOrder) { p.ProductDetails[0].Amount = "1.0" },
		func(p *PayOrder) { p.ProductDetails[0].Description = strings.Repeat("字", 501) },
		func(p *PayOrder) { p.Payer.IdType = "01" },
		func(p *PayOrder) { p.Payer.IdNum = "TEST" },
		func(p *PayOrder) { p.SplitMark = "SPLIT" },
		func(p *PayOrder) { p.LimitAccType = "UNKNOWN" },
		func(p *PayOrder) { p.LimitAccType = "ONLY_DEBIT_CARD,DISABLE_CREDIT_CARD" },
		func(p *PayOrder) { p.LimitAccType = "ALIPAY_HB_FQ_NUM_3,ALIPAY_HB_FQ_NUM_6" },
		func(p *PayOrder) { p.NeedOpenLink = "2" },
		func(p *PayOrder) { p.SubsidyAmount = "-1" },
		func(p *PayOrder) { p.SubsidyMark = "NOT_DO_SUBSIDY"; p.SubsidyAmount = "1" },
		func(p *PayOrder) { p.SubsidyDetail = make([]SubsidyDetail, 6) },
		func(p *PayOrder) {
			p.SubsidyDetail = []SubsidyDetail{{SubsidyMerchantId: "S", SubsidyDetailAmount: "-1"}}
		},
		func(p *PayOrder) { p.WeboxParams = &WeboxParams{PayAuthType: "OTHER"} },
		func(p *PayOrder) { p.InstalmentParams = &InstalmentParams{StoreNo: "STORE"} },
		func(p *PayOrder) { p.LanguageType = "NONE" },
	}
	for i, change := range cases {
		req := samplePay()
		change(&req)
		if !errors.Is(ValidatePay(req), ErrInput) {
			t.Errorf("case %d accepted", i)
		}
	}
	p := samplePay()
	p.PaymentModeCode = ""
	p.Payer = Payer{IdType: "IDCARD"}
	p.Timeout = "1440"
	p.LanguageType = "ZH"
	p.LimitAccType = "ALIPAY_HB_FQ_NUM_3,ONLY_DEBIT_CARD"
	if err := ValidatePay(p); err != nil {
		t.Fatal(err)
	}
	p.PaymentModeCode = "OFFLINE-EXCLUSIVE_PRO"
	p.SerialNumber = "SERIAL"
	p.SubsidyMark = "DO_SUBSIDY"
	p.SubsidyDetail = []SubsidyDetail{{SubsidyMerchantId: "S", SubsidyDetailAmount: "1"}}
	if err := ValidatePay(p); err != nil {
		t.Fatal(err)
	}
}

func TestProductAmountInFen(t *testing.T) {
	p := samplePay()
	if err := p.CheckProductAmount(); err != nil {
		t.Fatal(err)
	}
	p.ProductDetails = append(p.ProductDetails, ProductDetail{Name: "封面", Amount: "1", Quantity: 3})
	if err := p.CheckProductAmount(); !errors.Is(err, ErrIdentity) {
		t.Fatal("missed difference")
	}
	if err := ValidatePay(p); err != nil {
		t.Fatal("separate price check should be optional")
	}
	p.OrderAmount = "103"
	if err := p.CheckProductAmount(); err != nil {
		t.Fatal(err)
	}
	p.ProductDetails[0].Amount = strings.Repeat("9", 18)
	p.ProductDetails[0].Quantity = 100
	if err := p.CheckProductAmount(); !errors.Is(err, ErrIdentity) {
		t.Fatal("overflow")
	}
	p.ProductDetails[0].Quantity = 0
	if err := p.CheckProductAmount(); !errors.Is(err, ErrInput) {
		t.Fatal("invalid quantity")
	}
	if err := (PayOrder{}).CheckProductAmount(); !errors.Is(err, ErrInput) {
		t.Fatal("missing products")
	}
}
