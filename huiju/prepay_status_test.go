package huiju

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestLegacyPrepayOutcome(t *testing.T) {
	for _, tc := range []struct {
		code, trade, result, picture string
		processing, rejected         bool
	}{
		{"100", "JP", "launch", "", false, false},
		{"102", "", "", "", true, false},
		{"10083001", "JP", "", "", true, false},
		{"101", "", "", "", false, false},
		{"10080000", "", "", "", false, false},
		{"10080003", "", "", "", false, false},
		{"10080004", "", "", "", false, true},
		{"10080059", "JP", "", "", false, false},
		{"10080059", "", "launch", "", false, false},
		{"10080059", "", "", "image", false, false},
		{"10080059", "", "", "", false, true},
		{"999999", "", "", "", false, false},
		{"", "", "", "", false, false},
	} {
		reply := &UniPayApiResponse{RaCode: StringOrNumber(tc.code), R7TrxNo: tc.trade, RcResult: tc.result, RdPic: tc.picture}
		if reply.Processing() != tc.processing || reply.Rejected() != tc.rejected {
			t.Errorf("unexpected prepayment state: %s", tc.code)
		}
	}
	var empty *UniPayApiResponse
	if empty.Processing() || empty.Rejected() {
		t.Fatal("nil response classified")
	}
}

func TestLegacyPrepayBindsSignedResponse(t *testing.T) {
	for _, mode := range []string{"processing", "other memo", "other version", "wrong field case", "unrelated extension"} {
		t.Run(mode, func(t *testing.T) {
			client := New("M", "fixture-secret", true)
			client.SetHTTPClient(&http.Client{Transport: queryFixtureTransport(func(r *http.Request) (*http.Response, error) {
				values := map[string]string{"r0_Version": "2.6", "r1_MerchantNo": "M", "r2_OrderNo": "ORDER", "r3_Amount": "1.00", "r4_Cur": "1", "r5_Mp": "M+A", "r6_FrpCode": "ALIPAY_H5", "ra_Code": "102"}
				switch mode {
				case "other memo":
					values["r5_Mp"] = "M A"
				case "other version":
					values["r0_Version"] = "0.1"
				case "wrong field case":
					delete(values, "ra_Code")
					values["RA_code"] = "10080059"
				case "unrelated extension":
					values["extension"] = "unused"
				}
				raw := legacyResponseBody(unionPrepayFields, values)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw)), Request: r}, nil
			})})
			v, err := client.UniPayApi(prepayFixture("ALIPAY_H5").Set("p7_Mp", "M+A"))
			switch mode {
			case "processing", "unrelated extension":
				if err != nil || !v.Processing() || v.Rejected() {
					t.Fatal("processing outcome lost", err)
				}
			case "wrong field case":
				if v != nil || err == nil {
					t.Fatal("unsigned case alias accepted")
				}
			default:
				if v != nil || !errors.Is(err, ErrIdentity) {
					t.Fatal("unbound response", err)
				}
			}
		})
	}
}
