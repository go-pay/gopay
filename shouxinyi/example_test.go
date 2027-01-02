package shouxinyi_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paytest"
	"github.com/go-pay/gopay/shouxinyi"
)

func ExamplePayOrder_CheckProductAmount() {
	order := shouxinyi.PayOrder{OrderAmount: "123", ProductDetails: []shouxinyi.ProductDetail{{Name: "图书", Quantity: 3, Amount: "41"}}}
	fmt.Println(order.CheckProductAmount() == nil)
	// Output: true
}

func TestQueryContract(t *testing.T) {
	keys := paytest.NewKeys(t)
	client, err := shouxinyi.NewClient("M", "P", keys.Merchant, &keys.Platform.PublicKey, "https://gateway.invalid")
	if err != nil {
		t.Fatal(err)
	}
	original := paytest.Query{Merchant: "M", Order: "ORDER", Transaction: "TX", Amount: "123", Status: "SUCCESS"}
	paytest.RunQuery(t, paytest.Contract{
		Original: original, Pending: "INIT", Failed: "FAILED", OtherAmount: "124",
		Lookup: func(ctx context.Context, h *http.Client) (*paytest.Query, error) {
			c, err := client.WithHTTPClient(h)
			if err != nil {
				return nil, err
			}
			v, err := c.QueryOrderDetail(ctx, original.Order, original.Amount)
			if v == nil {
				return nil, err
			}
			if v.SerialNumber != original.Transaction {
				return nil, shouxinyi.ErrIdentity
			}
			return &paytest.Query{Merchant: v.MerchantId, Order: v.RequestId, Transaction: v.SerialNumber, Amount: v.OrderAmount, Status: v.Status}, err
		},
		Respond: func(t *testing.T, r *http.Request, v paytest.Case) *http.Response {
			if r.Method != "POST" || r.URL.Path != "/onlinePay/query" || r.Header.Get("merchantId") != "M" || r.Header.Get("requestId") != "ORDER" || r.Header.Get("encryptKey") == "" {
				t.Fatal("unexpected payment query")
			}
			// 仅用于独立的测试应答编码，按当前渠道协议固定字段顺序。
			source := strings.Join([]string{v.Merchant, v.Amount, "CNY", "P", v.Order, v.Transaction, v.Status, ""}, "#")
			digest := sha1.Sum([]byte(source))
			hash := md5.Sum(digest[:])
			signer := keys.Platform
			if v.BadSign {
				signer = keys.Merchant
			}
			sig, err := rsa.SignPKCS1v15(rand.Reader, signer, crypto.MD5, hash[:])
			if err != nil {
				t.Fatal(err)
			}
			sign := base64.StdEncoding.EncodeToString(sig)
			if v.OmitSign {
				sign = ""
			}
			if v.AlterAmount {
				v.Amount = "124"
			}
			raw := fmt.Sprintf(`{"merchantId":"%s","partnerId":"P","requestId":"%s","orderAmount":"%s","orderCurrency":"CNY","serialNumber":"%s","status":"%s","hmac":"%s"}`, v.Merchant, v.Order, v.Amount, v.Transaction, v.Status, sign)
			if v.Duplicate {
				raw = strings.Replace(raw, "{", `{"requestId":"DUP",`, 1)
			}
			return encryptedReply(t, r, raw, &keys.Merchant.PublicKey)
		},
	})
}

func encryptedReply(t *testing.T, r *http.Request, raw string, pub *rsa.PublicKey) *http.Response {
	t.Helper()
	key := []byte(rand.Text()[:16])
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	n := aes.BlockSize - len(raw)%aes.BlockSize
	data := append([]byte(raw), bytes.Repeat([]byte{byte(n)}, n)...)
	for i := 0; i < len(data); i += aes.BlockSize {
		block.Encrypt(data[i:], data[i:])
	}
	encrypted, err := rsa.EncryptPKCS1v15(rand.Reader, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.StdEncoding.EncodeToString
	response := paytest.Reply(r, `{"data":"`+enc(data)+`"}`)
	response.Header.Set("encryptKey", enc(encrypted))
	return response
}
