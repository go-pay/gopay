package gopaycli

import (
	"context"
	"net/http"

	"github.com/go-pay/gopay/huiju"
)

func faceCommands() []command {
	const auth = "merchant-no sign-type order-no request-file" + keyFlags
	return []command{
		{"huiju face-apply", submit, "申请核身，只将跳转链接和申请流水写入私有文件", auth + " return-url notify-url source launch-file", prepareFace},
		{"huiju face-query", query, "查询原核身申请，按可选申请文件核对流水", auth + " receipt-file", prepareFace},
		{"huiju face-notify", verify, "验证原始核身通知，核对申请单号与已保存的流水", auth + " notify-file receipt-file", prepareFace},
	}
}

func prepareFace(c *call) error {
	if err := c.fastpayIdentity(); err != nil {
		return err
	}
	a := c.args
	c.scope, c.Reference = "face", a["order-no"]
	if !validOrder(c.Reference, 50) {
		return invalid("invalid face order")
	}
	var req huiju.FaceApplyRequest
	var reference string
	if c.kind == submit {
		if a["launch-file"] == "" {
			return invalid("provide --launch-file to receive the private face URL")
		}
		fields, err := c.textFields("name id_no")
		if err != nil {
			return err
		}
		req = huiju.FaceApplyRequest{OrderNo: c.Reference, Name: fields["name"], IDNo: fields["id_no"], ReturnURL: a["return-url"], CallbackURL: a["notify-url"], Source: a["source"]}
		if err := huiju.ValidateFaceApply(req); err != nil {
			return err
		}
	} else if c.kind == verify || len(c.body) > 0 {
		fields, err := c.textFields("mch_no mch_order_no face_trx_no face_url")
		if err != nil || fields["mch_no"] != c.merchant || fields["mch_order_no"] != c.Reference || !validID(fields["face_trx_no"], 50) {
			return invalid("provide the matching face order and transaction file")
		}
		reference = fields["face_trx_no"]
	}
	c.execute = func(ctx context.Context, h *http.Client) (evidence, error) {
		client, err := c.fastpayClient(h)
		if err != nil {
			return evidence{}, err
		}
		if c.kind == submit {
			start, err := client.FaceApply(ctx, req)
			if err != nil {
				return evidence{}, err
			}
			launch := map[string]string{"mch_no": c.merchant, "mch_order_no": start.OrderNo, "face_url": start.FaceURL}
			if start.FaceTrxNo != "" {
				if !validID(start.FaceTrxNo, 32) {
					return evidence{}, huiju.ErrIdentity
				}
				launch["face_trx_no"] = start.FaceTrxNo
			}
			return evidence{Outcome: "accepted", launch: launch}, nil
		}
		var v *huiju.FaceResult
		switch {
		case c.kind == verify:
			v, err = client.VerifyFaceCallbackDetail(ctx, c.notice, c.Reference, reference)
		case reference != "":
			v, err = client.FaceQueryDetail(ctx, c.Reference, reference)
		default:
			v, err = client.FaceQuery(ctx, c.Reference)
		}
		if err != nil {
			return evidence{}, err
		}
		if !validID(v.FaceTrxNo, 50) {
			return evidence{}, huiju.ErrIdentity
		}
		usable := v.Usable()
		ev := evidence{Status: v.Status, Usable: &usable}
		switch v.Status {
		case "100":
			ev.Outcome = "observed"
			if usable {
				ev.receipt = map[string]string{"mch_no": c.merchant, "mch_order_no": v.OrderNo, "face_trx_no": v.FaceTrxNo}
			}
		case "101":
			ev.Outcome = "failed"
		case "102", "107", "108":
			ev.Outcome = "pending"
		}
		return ev, nil
	}
	return nil
}
