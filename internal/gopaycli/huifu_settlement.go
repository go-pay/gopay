package gopaycli

import (
	"context"
	"net/http"
	"os"

	"github.com/go-pay/gopay/huifu"
)

func prepareSettlement(c *call) error {
	if err := c.huifuIdentity(); err != nil {
		return err
	}
	a := c.args
	c.Reference, c.Amount, c.Unit = a["request-no"], a["amount"], "yuan"
	c.Arrival = a["into-acct-date-type"]
	if !validID(c.Reference, 128) || a["transaction"] != "" && !validID(a["transaction"], 128) || !validYuan(c.Amount) {
		return invalid("invalid settlement request, amount or transaction")
	}
	if c.kind == submit {
		// 同商户的取现、代发共用原号查询路径，提交占位也必须相同。
		c.scope = "settlement"
		return c.settlementSubmission()
	}
	c.SettlementKind = a["product"]
	orig := huifu.SettlementOrder{Kind: c.SettlementKind, ReqDate: a["request-date"], ReqSeqID: c.Reference, HFSeqID: a["transaction"], HuifuID: c.merchant, CashAmount: c.Amount}
	if err := orig.Validate(); err != nil {
		return err
	}
	if c.kind == verify && (len(c.body) == 0 || a["format"] != "" && a["format"] != "json" && a["format"] != "form") {
		return invalid("provide the original settlement notice")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		cfg, err := c.huifuConfig(h)
		if err != nil {
			return evidence{}, err
		}
		var result *huifu.SettlementResult
		if c.kind == verify {
			verifier, e := huifu.NewVerifier(cfg)
			if e != nil {
				return evidence{}, e
			}
			verifyResult := verifier.VerifySettlementNotify
			if a["format"] == "form" {
				verifyResult = verifier.VerifySettlementFormNotify
			}
			result, err = verifyResult(c.body, orig)
		} else {
			client, e := huifu.NewClient(cfg)
			if e != nil {
				return evidence{}, e
			}
			result, err = client.V2SettlementQuery(ctx, orig)
		}
		if err != nil {
			return evidence{}, err
		}
		return settlementEvidence(result), nil
	}
	return nil
}

func settlementEvidence(r *huifu.SettlementResult) evidence {
	ev := evidence{ReturnCode: r.RespCode, Status: r.TransStatus, Transaction: r.HFSeqID, Fee: r.FeeAmount,
		ChannelStatus: r.ChannelStatus, AcctStatus: r.AcctStatus, MessageType: r.MsgType}
	switch {
	case r.IsReversed():
		ev.IsReversed = true
		ev.Outcome = "reversed"
	case r.IsSuccess():
		ev.Outcome = "succeeded"
	case r.TransStatus == "P":
		ev.Outcome = "pending"
	case r.TransStatus == "F" && r.ChannelStatus != "S":
		ev.Outcome = "failed"
	}
	return ev
}

func (c *call) settlementSubmission() error {
	a := c.args
	var submit func(context.Context, *huifu.Client) (*huifu.SettlementAck, error)
	switch c.name {
	case "huifu encashment-submit":
		fields, err := c.textFields("token_no acct_id enchashment_channel fee_type remark")
		if err != nil {
			return err
		}
		r := huifu.EncashmentRequest{HuifuID: c.merchant, ReqDate: a["request-date"], ReqSeqID: c.Reference, CashAmount: c.Amount,
			IntoAcctDateType: c.Arrival, NotifyURL: a["notify-url"], TokenNo: fields["token_no"], AcctID: fields["acct_id"],
			EnchashmentChannel: fields["enchashment_channel"], FeeType: fields["fee_type"], Remark: fields["remark"]}
		if err := r.Validate(); err != nil {
			return err
		}
		c.SettlementKind, c.FeeType = huifu.SettlementEncashment, r.FeeType
		submit = func(ctx context.Context, client *huifu.Client) (*huifu.SettlementAck, error) {
			return client.V2SettlementEncashment(ctx, r)
		}
	case "huifu surrogate-submit":
		fields, err := c.textFields("purpose_desc province area bank_code correspondent_code subbranch_bank_name bank_account_name card_acct_type bank_card_no certificate_no certificate_type")
		if err != nil {
			return err
		}
		r := huifu.SurrogateRequest{HuifuID: c.merchant, ReqDate: a["request-date"], ReqSeqID: c.Reference, CashAmount: c.Amount, IntoAcctDateType: c.Arrival,
			NotifyURL: a["notify-url"], PurposeDesc: fields["purpose_desc"], Province: fields["province"], Area: fields["area"], BankCode: fields["bank_code"],
			CorrespondentCode: fields["correspondent_code"], SubbranchBankName: fields["subbranch_bank_name"], BankAccountName: fields["bank_account_name"],
			CardAcctType: fields["card_acct_type"], BankCardNo: fields["bank_card_no"], CertificateNo: fields["certificate_no"], CertificateType: fields["certificate_type"]}
		if err := r.Validate(); err != nil {
			return err
		}
		c.SettlementKind, c.AccountType = huifu.SettlementSurrogate, r.CardAcctType
		submit = func(ctx context.Context, client *huifu.Client) (*huifu.SettlementAck, error) {
			return client.V2SettlementSurrogate(ctx, r)
		}
	default:
		return invalid("unknown settlement kind")
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		cfg, err := c.huifuConfig(h)
		if err != nil {
			return evidence{}, err
		}
		if c.SettlementKind == huifu.SettlementSurrogate {
			const env = "GOPAY_HUIFU_RSA_ENCRYPT_PUBLIC_KEY"
			if _, configured := os.LookupEnv(env); configured || a["encryption-key-file"] != "" || cfg.SignType == huifu.SignTypeSM2 {
				cfg.RsaEncryptPublicKey, err = readKey(a["encryption-key-file"], env)
				if err != nil {
					return evidence{}, err
				}
			}
		}
		client, err := huifu.NewClient(cfg)
		if err != nil {
			return evidence{}, err
		}
		ack, err := submit(ctx, client)
		if err != nil {
			return evidence{}, err
		}
		ev := evidence{ReturnCode: ack.RespCode, Status: ack.TransStat, Transaction: ack.HFSeqID, Outcome: "accepted"}
		if ack.TransStat == "F" {
			ev.Outcome = "failed"
		}
		return ev, nil
	}
	return nil
}
