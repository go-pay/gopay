package huiju

import (
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type queryFixtureTransport func(*http.Request) (*http.Response, error)

func (f queryFixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestOrderQueryVerifiedFixtures(t *testing.T) {
	var cli = New("FIXTURE-MERCHANT", "fixture-key", true)
	for _, tc := range []struct {
		name                          string
		field, value                  string
		unsigned, tampered, httpError bool
		wantError                     bool
	}{
		{name: "valid"}, {name: "wrong merchant", field: "r1_MerchantNo", value: "OTHER", wantError: true},
		{name: "wrong order", field: "r2_OrderNo", value: "OTHER", wantError: true},
		{name: "missing signature", unsigned: true, wantError: true}, {name: "tampered", tampered: true, wantError: true},
		{name: "http error", httpError: true, wantError: true}, {name: "failed query", field: "rb_Code", value: "999"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var fields = map[string]interface{}{"r0_Version": "2.6", "r1_MerchantNo": "FIXTURE-MERCHANT", "r2_OrderNo": "ORDER", "r3_Amount": json.Number("1.00"), "r4_ProductName": "Product", "r5_TrxNo": "PROVIDER", "r6_BankTrxNo": "BANK", "ra_Status": json.Number("100"), "rb_Code": json.Number("100")}
			if tc.field != "" {
				fields[tc.field] = tc.value
			}
			var signed strings.Builder
			for _, field := range orderQuerySignFields {
				if value := fields[field]; value != nil {
					switch v := value.(type) {
					case string:
						signed.WriteString(v)
					case json.Number:
						signed.WriteString(v.String())
					}
				}
			}
			signed.WriteString(cli.apiKey)
			if !tc.unsigned {
				fields["hmac"] = strings.ToUpper(orderQueryDigest(signed.String()))
			}
			if tc.tampered {
				fields["r3_Amount"] = json.Number("2.00")
			}
			var body, err = json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			var count int
			var httpClient = &http.Client{Transport: queryFixtureTransport(func(req *http.Request) (*http.Response, error) {
				count++
				if req.URL.String() != verifiedOrderQueryURL || req.Method != http.MethodPost {
					t.Fatalf("wrong destination/method: %s %s", req.Method, req.URL)
				}
				if err := req.ParseForm(); err != nil {
					t.Fatal(err)
				}
				if req.Form.Get("p2_OrderNo") != "ORDER" || req.Form.Get("hmac") != orderQueryDigest("2.6FIXTURE-MERCHANTORDERfixture-key") {
					t.Fatal("query request signature/identity lost")
				}
				var status = http.StatusOK
				if tc.httpError {
					status = http.StatusInternalServerError
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(string(body))), Header: make(http.Header), Request: req}, nil
			})}
			var result, queryErr = cli.queryOrderVerifiedWithClient(httpClient, "ORDER")
			if (queryErr != nil) != tc.wantError {
				t.Fatalf("err=%v wantError=%v", queryErr, tc.wantError)
			}
			if count != 1 {
				t.Fatalf("unexpected retries %d", count)
			}
			if queryErr == nil && result["r3_Amount"] != "1.00" {
				t.Fatalf("numeric lexeme lost: %+v", result)
			}
		})
	}
}

func TestOrderQueryTransportSecurity(t *testing.T) {
	var cli = newOrderQueryHTTPClient()
	var transport = cli.Transport.(*http.Transport)
	if transport.TLSClientConfig.InsecureSkipVerify || transport.TLSClientConfig.MinVersion < tls.VersionTLS12 || transport.TLSClientConfig.RootCAs != nil || cli.Timeout <= 0 {
		t.Fatal("query TLS/timeout requirements missing")
	}
	if cli.CheckRedirect(&http.Request{}, nil) == nil {
		t.Fatal("query redirect unexpectedly allowed")
	}
}
