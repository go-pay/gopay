package gopaycli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pay/gopay/internal/paywire"
)

func TestReceiptIsBoundToReservedPlan(t *testing.T) {
	dir := privateDir(t)
	sms := reservationCall(0)
	sms.scope = "sms"
	confirm := reservationCall(0)
	confirm.scope = "payment"
	receipt := map[string]string{"raw": "sensitive"}
	if recordReceipt(dir, sms, receipt) == nil {
		t.Error("saved receipt without original request")
	}
	if err := reserve(dir, sms); err != nil {
		t.Fatal(err)
	}
	if recordReceipt(dir, sms, map[string]string{"raw": strings.Repeat("x", paywire.Limit)}) == nil {
		t.Error("saved unreadable receipt")
	}
	if err := recordReceipt(dir, sms, receipt); err != nil {
		t.Fatal(err)
	}
	if err := recordReceipt(dir, sms, receipt); !errors.Is(err, os.ErrExist) {
		t.Error("rewrote receipt marker")
	}
	path := filepath.Join(dir, "receipt.json")
	if err := saveLaunch(path, receipt); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	confirm.requireReceipt = &receiptCheck{source: reference{sms.scope, sms.Reference}, digest: hash(raw), plan: hash([]byte("OTHER"))}
	if reserve(dir, confirm) == nil {
		t.Error("accepted another intent")
	}
	confirm.requireReceipt.plan = sms.digest()
	if err := reserve(dir, confirm); err != nil {
		t.Fatal(err)
	}
	if err := reserve(dir, confirm); !errors.Is(err, os.ErrExist) {
		t.Error("duplicate confirmation")
	}
}
