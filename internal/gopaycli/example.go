package gopaycli

import (
	"encoding/json"
	"strings"

	"github.com/go-pay/gopay/huifu"
)

// 示例只使用合成标识和保留域名，不含执行开关、真实密钥或可消费的验证码。
var demoArguments = map[string]string{
	"into-acct-date-type": "T1",
	"snapshot-date":       "2020-01-02",
	"payment-date":        "20261130",
	"pay-type":            "BANK_TRANSFER",
	"merchant-no":         "DEMO", "merchant-id": "DEMO", "sys-id": "DEMO", "product-id": "PRODUCT", "parent-merchant-no": "PARENT",
	"order-no": "ORDER01", "request-id": "REQ01", "batch-no": "BATCH01", "request-no": "REQ01", "refund-no": "REF01", "order-id": "PAYMENT_SERIAL",
	"amount": "0.01", "amount-fen": "1", "original-amount": "1.00", "goods-name": "图书", "product-name": "图书", "trade-merchant-no": "SHOP",
	"notify-url": "https://shop.invalid/notify", "page-url": "https://shop.invalid/return", "return-url": "https://shop.invalid/return",
	"request-time": "2026-12-01 10:11:12", "request-date": "20261201", "transaction": "PLATFORM01",
	"product": "WEIXIN_NATIVE", "pay-way-code": "ICBC_NET_B2C", "channel": "ALIPAY", "operation": "sign", "path": huifu.ScanpayQueryPath,
	"request-file": "-", "notify-file": "./notification.json", "launch-file": "./new-launch.json", "receipt-file": "./new-receipt.json", "sms-file": "./sms-receipt.json",
}

func (h *commandHelp) example(cmd command) {
	h.ExampleArgs = strings.Fields(cmd.name)
	inputs := h.Required
	if cmd.name == "yeepay recharge-submit" {
		inputs = append(append([]string{}, inputs...), "launch-file")
	}
	if cmd.kind == routed || cmd.name == "huiju agreement-sign-sms" {
		inputs = append(append([]string{}, inputs...), "amount")
	}
	for _, k := range inputs {
		v := demoArguments[k]
		switch k {
		case "order-no":
			if strings.HasPrefix(cmd.name, "huiju legacy-payout-") {
				v = "DEMOORDER001"
			}
		case "product":
			if strings.HasPrefix(cmd.name, "huiju netbank-") {
				v = "NET_B2C"
			}
			if strings.HasPrefix(cmd.name, "huifu settlement-") {
				v = "encashment"
			}
		case "request-file":
			if cmd.kind == verify && !containsOption(cmd.flags, "notify-file") {
				v = "./notification.json"
				if strings.HasPrefix(cmd.name, "yeepay ") {
					v = "./notification.form"
				}
				h.Files = append(h.Files, "--request-file 输入收到的原始通知字节，需原单与匹配的验签配置。")
			} else {
				h.Stdin = exampleBody(cmd.name)
				h.Files = append(h.Files, "--request-file - 从标准输入读取一份 JSON，亦可指定私有文件。")
			}
		case "notify-file":
			h.Files = append(h.Files, "--notify-file 输入平台异步通知的原始 JSON。")
		case "receipt-file":
			h.Files = append(h.Files, "--receipt-file 在私有目录创建新文件保存申请回执。")
		case "launch-file":
			h.Files = append(h.Files, "--launch-file 在私有目录创建新文件保存调起材料。")
		case "sms-file":
			h.Files = append(h.Files, "--sms-file 输入同产品上一步生成的原始短信回执文件。")
		}
		h.ExampleArgs = append(h.ExampleArgs, "--"+k, v)
	}
}

func exampleBody(command string) json.RawMessage {
	var s string
	switch command {
	case "huiju legacy-payout-query", "huiju legacy-payout-notify":
		s = `{"receiverAccountNoEnc":"DEMO_ACCOUNT","receiverNameEnc":"DEMO_HOLDER"}`
	case "huifu encashment-submit":
		s = `{"token_no":"DEMO_CARD"}`
	case "huifu surrogate-submit":
		s = `{"purpose_desc":"货款","bank_account_name":"DEMO_NAME","card_acct_type":"P","bank_card_no":"DEMO_ACCOUNT","certificate_no":"DEMO_ID","certificate_type":"01"}`
	case "huifu quickpay-sms":
		s = `{"user_huifu_id":"DEMO_USER","card_bind_id":"DEMO_CARD","nucc_data":{"goods_short_name":"图书"},"terminal_device_data":{"device_type":"4","device_ip":"192.0.2.1"},"risk_check_data":{"ip_addr":"192.0.2.1"}}`
	case "huifu quickpay-confirm":
		s = `{"sms_code":"000000"}`
	case "huifu online-refund-submit":
		s = `{"terminal_device_data":{"device_type":"4","device_ip":"192.0.2.1"},"risk_check_data":{"ip_addr":"192.0.2.1"}}`
	case "huifu quickpay-frontpay":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"FRONT01","trans_amt":"0.01","order_type":"P","request_type":"P","notify_url":"https://shop.invalid/pay","extend_pay_data":{"goods_short_name":"图书","biz_tp":"100001","gw_chnnl_tp":"01"},"terminal_device_data":{"device_type":"4","device_ip":"192.0.2.1"},"risk_check_data":{"ip_addr":"192.0.2.1"}}`
	case "huifu withhold-pay":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"WITHHOLD_PAY01","user_huifu_id":"DEMO_USER","card_bind_id":"DEMO_TOKEN","trans_amt":"0.01","goods_desc":"图书","withhold_type":"D0","notify_url":"https://shop.invalid/pay","extend_pay_data":{"goods_desc":"图书"},"risk_check_data":{"ip_addr":"192.0.2.1"},"terminal_device_data":{"device_type":"4","device_ip":"192.0.2.1"}}`
	case "huifu card-bind":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ01","out_cust_id":"DEMO_USER","card_no":"DEMO_CARD","card_name":"DEMO_NAME","cert_no":"DEMO_ID","cert_validity_type":"1","cert_begin_date":"20200101","mobile_no":"13800000000"}`
	case "huifu card-confirm":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ02","org_req_seq_id":"REQ01","org_req_date":"20261201","verify_code":"000000"}`
	case "huifu card-query":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ03","out_cust_id":"DEMO_USER"}`
	case "huifu card-unbind":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ04","out_cust_id":"DEMO_USER","token_no":"DEMO_TOKEN"}`
	case "huifu withhold-bind":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ05","return_url":"https://shop.invalid/return","out_cust_id":"DEMO_USER","order_id":"ORDER01","order_date":"20261201","card_id":"DEMO_CARD","card_name":"DEMO_NAME","cert_type":"01","cert_id":"DEMO_ID","card_mp":"13800000000","cert_validity_type":"1","cert_begin_date":"20200101","dc_type":"D"}`
	case "huifu withhold-page":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ06","order_id":"ORDER01","order_date":"20261201"}`
	case "huifu withhold-query":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ07","out_cust_id":"DEMO_USER","order_id":"ORDER01","order_date":"20261201"}`
	case "huifu bind-cardinfo-query":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ08","product_id":"PRODUCT","card_name":"DEMO_NAME","cert_type":"01","cert_no":"DEMO_ID","card_mobile":"13800000000","notify_url":"https://shop.invalid/card"}`
	case "huifu bank-query":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ09","biz_type":"QUICK_PAY","dc_type":"D"}`
	case "yeepay account-book-query":
		s = `{"ypAccountBookNo":"DEMO_BOOK"}`
	case "yeepay aggregate-prepay":
		s = `{"channel":"ALIPAY","payWay":"USER_SCAN","scene":"OFFLINE","userIp":"192.0.2.1"}`
	case "yeepay payout-validate", "yeepay payout-submit":
		s = `{"receiveType":"REAL_TIME","receiverAccountNo":"DEMO_ACCOUNT","receiverAccountName":"DEMO_NAME","bankAccountType":"DEBIT_CARD","receiverBankCode":"BANK"}`
	case "yeepay yjzf-firstpay":
		s = `{"token":"DEMO_TOKEN","version":"1.0","userIp":"192.0.2.1","userNo":"DEMO_USER","userType":"PERSON","cardNo":"DEMO_CARD","owner":"DEMO_NAME","idNo":"DEMO_ID","phoneNo":"13800000000"}`
	case "yeepay yjzf-bindpay":
		s = `{"token":"DEMO_TOKEN","version":"1.0","userIp":"192.0.2.1","userNo":"DEMO_USER","userType":"PERSON","bindId":"DEMO_BIND"}`
	case "yeepay yjzf-sendsms":
		s = `{"token":"DEMO_TOKEN","version":"1.0","recordId":"REQ01"}`
	case "yeepay yjzf-confirm":
		s = `{"token":"DEMO_TOKEN","version":"1.0","recordId":"REQ01","verifyCode":"000000"}`
	case "huiju remit-submit", "huiju remit-query", "huiju remit-notify":
		s = `{"receiver_account_no":"DEMO_ACCOUNT","receiver_name":"DEMO_NAME","receiver_account_type":"201","paid_desc":"货款","paid_use":"204"}`
	case "huiju batch-remit-submit", "huiju batch-remit-query", "huiju batch-remit-notify":
		s = `[{"merchant_order_no":"ITEM01","receiver_account_no":"DEMO_ACCOUNT","receiver_name":"DEMO_NAME","receiver_account_type":"201","paid_amount":"0.01","paid_desc":"货款","paid_use":"204"}]`
	case "huiju face-apply":
		s = `{"name":"DEMO_NAME","id_no":"` + strings.Repeat("0", 17) + `X"}`
	case "huiju face-notify":
		s = `{"mch_no":"DEMO","mch_order_no":"ORDER01","face_trx_no":"DEMO_TX"}`
	case "huiju agreement-gw-sign":
		s = `{"payer_name":"DEMO_NAME","id_type":"1","id_no":"DEMO_ID","bank_card_type":"1","bank_code":"CMBC"}`
	case "huiju agreement-pay", "huiju agreement-pay-sms", "huiju agreement-unsign":
		s = `{"sign_no":"DEMO_SIGN"}`
	case "huiju agreement-sign-sms", "huiju direct-pay-sms":
		s = `{"payer_name":"DEMO_NAME","id_type":"1","id_no":"DEMO_ID","bank_card_no":"DEMO_CARD","mobile_no":"DEMO_PHONE"}`
	case "huiju agreement-sms-sign", "huiju agreement-sms-pay", "huiju direct-sms-pay":
		s = `{"sms_code":"DEMO_ONLY"}`
	case "huifu request":
		s = `{"huifu_id":"DEMO","org_req_date":"20261201","org_req_seq_id":"REQ01"}`
	case "huifu v4-create":
		s = `{"huifu_id":"DEMO","req_date":"20261201","req_seq_id":"REQ01","trade_type":"A_NATIVE","goods_desc":"图书","trans_amt":"0.01"}`
	case "huifu v4-refund":
		s = `{"huifu_id":"DEMO","req_date":"20261202","req_seq_id":"REF01","org_req_date":"20261201","org_req_seq_id":"REQ01","ord_amt":"0.01"}`
	case "huifu v2-close", "huifu v2-close-query":
		s = `{"huifu_id":"DEMO","req_date":"20261202","req_seq_id":"NEW01","org_req_date":"20261201","org_req_seq_id":"REQ01"}`
	case "shouxinyi payment-submit":
		s = `{"notifyUrl":"https://shop.invalid/payment","callbackUrl":"https://shop.invalid/return","clientIp":"192.0.2.1","productDetails":[{"name":"图书","quantity":1,"amount":"1"}],"payer":{}}`
	case "shouxinyi transfer-submit":
		s = `{"name":"DEMO_NAME","bankCardNum":"DEMO_ACCOUNT"}`
	}
	if s == "" {
		return nil
	}
	return json.RawMessage(s)
}
