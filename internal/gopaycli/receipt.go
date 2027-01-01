package gopaycli

import (
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/go-pay/gopay/internal/paywire"
)

// 指令摘要与回执摘要分开保存，核对由原请求提供、平台未必回显的字段。
// 只保护共享此受控状态目录的进程，仍需独立验证原始报文的渠道签名。
type receiptCheck struct {
	source reference
	plan   string
	digest string
}

func recordReceipt(dir string, c *call, receipt map[string]string) error {
	root, err := openStateRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	name := c.reservationName(reference{c.scope, c.Reference})
	digest := c.digest()
	if len(receipt) == 0 || !recordedDigest(root, name, digest) {
		return errors.New("missing original reservation")
	}
	receipt["plan_digest"] = digest
	raw, err := json.Marshal(receipt)
	if err != nil || len(raw) >= paywire.Limit {
		return errors.New("invalid receipt")
	}
	return writeDigest(root, name+".receipt", hash(append(raw, '\n')))
}

func writeDigest(root *os.Root, name, digest string) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := io.WriteString(f, digest+"\n")
	syncErr := f.Sync()
	return errors.Join(writeErr, syncErr, f.Close())
}

func recordedDigest(root *os.Root, name, digest string) bool {
	raw, err := readRegular(name, len(digest)+1, root.Lstat, root.Open)
	return err == nil && string(raw) == digest+"\n"
}
