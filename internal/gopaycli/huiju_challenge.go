package gopaycli

import (
	"errors"
	"maps"
	"os"
)

// 未核实的响应、超时以及任何实际扣款请求均不适用此分支。
func (c *call) paymentSMS() bool {
	return c.kind == submit && (c.name == "huiju agreement-pay-sms" || c.name == "huiju direct-pay-sms")
}

func (c *call) withoutFaceDigest() string {
	original := *c
	original.args = maps.Clone(c.args)
	delete(original.args, "face-file")
	original.attachments = maps.Clone(c.attachments)
	delete(original.attachments, "face-file")
	return original.digest()
}

// markSMSChallenge 只在平台已验签、业务码要求核身且回显原订单时调用。
// 原始占位永不解除。后续核身完成的申请使用另一个只写一次的占位。
func markSMSChallenge(dir string, c *call) error {
	if !c.paymentSMS() || c.args["face-file"] != "" {
		return errors.New("not an initial SMS request")
	}
	root, err := openStateRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	name := c.reservationName(reference{c.scope, c.Reference})
	digest := c.digest()
	if !recordedDigest(root, name, digest) {
		return errors.New("missing original reservation")
	}
	return writeDigest(root, name+".challenge", digest)
}

func (c *call) afterFace(root *os.Root, name string) bool {
	if !c.paymentSMS() || len(c.attachments["face-file"]) == 0 {
		return false
	}
	digest := c.withoutFaceDigest()
	return recordedDigest(root, name, digest) && recordedDigest(root, name+".challenge", digest)
}
