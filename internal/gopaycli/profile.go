package gopaycli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/go-pay/gopay/internal/paywire"
)

// loadProfile 只读取当前渠道的身份和密钥路径。配置文件不能决定动作、切换为联网或批准提交。
func (c *call) loadProfile() error {
	path := c.args["profile"]
	if path == "" {
		for _, env := range []string{
			"GOPAY_" + strings.ToUpper(c.Provider) + "_PROFILE",
			"GOPAY_PROFILE",
		} {
			if value := os.Getenv(env); value != "" {
				path = value
				break
			}
		}
		if path == "" {
			return nil
		}
	}
	raw, err := (runner{}).read(path, keyLimit)
	if err != nil {
		return invalid("cannot read profile")
	}
	var fields map[string]string
	if paywire.DecodeObject(raw, keyLimit, &fields) != nil || fields["provider"] != c.Provider {
		return invalid("profile must match the provider")
	}
	delete(fields, "provider")
	delete(c.args, "profile")
	for k, v := range fields {
		switch k {
		case "merchant-no", "parent-merchant-no", "merchant-id", "partner-id", "product-id", "sys-id", "environment", "sign-type", "response-sign-mode", "app-key", "merchant-private-key-file", "platform-public-key-file", "api-key-file", "encryption-key-file":
		default:
			return invalid("unsupported profile field")
		}
		if !containsOption(c.flags, k) || c.args[k] != "" || v == "" || v != strings.TrimSpace(v) || strings.ContainsAny(v, "\x00\r\n") {
			return invalid("invalid, unsupported or duplicated profile setting")
		}
		if strings.HasSuffix(k, "-file") && !filepath.IsAbs(v) {
			v = filepath.Join(filepath.Dir(path), v)
		}
		c.args[k] = v
	}
	return nil
}
