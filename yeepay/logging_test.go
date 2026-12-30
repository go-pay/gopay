package yeepay

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestSigningIsSilentAndDoesNotChangeApplicationLogging(t *testing.T) {
	logger := logrus.StandardLogger()
	var output bytes.Buffer
	previous := logger.Out
	logger.SetOutput(&output)
	t.Cleanup(func() { logger.SetOutput(previous) })
	c := contextTestClient(t, "https://fixture.invalid")
	if _, err := c.BuildRequest(t.Context(), "POST", cashierPath, map[string]string{"payerInfo": "SENSITIVE"}); err != nil {
		t.Fatal(err)
	}
	if output.Len() != 0 {
		t.Fatal("signing wrote to the application logger")
	}
	logger.Info("Authorization:normal application message")
	if !strings.Contains(output.String(), "normal application message") {
		t.Fatal("unexpected global logging hook")
	}
	raw, err := json.Marshal(c)
	if err != nil || strings.Contains(string(raw), "PrivateKey") {
		t.Fatal("key material exposed by client JSON")
	}
	c.SetHttpClient(&http.Client{Transport: yeepayRoundTripFunc(func(r *http.Request) (*http.Response, error) { return nil, errors.New("SENSITIVE") })})
	_, err = c.GetQuery(orderQueryPath, map[string]string{"orderId": "SENSITIVE"})
	if err == nil || strings.Contains(err.Error(), "SENSITIVE") {
		t.Fatal("transport error leaked query or upstream message")
	}
}
