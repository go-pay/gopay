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
	if !recordedDigest(root, name, digest) {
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
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(digest)+1) {
		return false
	}
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(f, int64(len(digest)+2)))
	return err == nil && string(raw) == digest+"\n"
}
