package huiju

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func faceFixtureEnvelope(t *testing.T, platform *rsa.PrivateKey, order, merchant, method, signType, status, used string) map[string]string {
	t.Helper()
	data, err := json.Marshal(map[string]string{
		"mch_order_no": order, "face_trx_no": "FACE_FIXTURE", "face_url": "https://kyc.fixture.invalid/start?token=fixture",
		"status": status, "used_status": used,
	})
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{"biz_code": "JS000000", "biz_msg": "成功", "mch_no": merchant, "rand_str": "fixture", "sign_type": signType, "data": string(data)}
	if method == MethodFaceCallback {
		fields["method"] = method
	} else {
		fields["resp_code"] = "SUCCESS"
		if method != "" {
			fields["method"] = method
		}
	}
	if signType == "3" {
		digest := sha512.Sum512([]byte(FastpaySignString(fields)))
		sig, err := rsa.SignPKCS1v15(rand.Reader, platform, crypto.SHA512, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		fields["sign"] = base64.StdEncoding.EncodeToString(sig)
	} else {
		fields["sign"], err = RsaSignMD5(FastpaySignString(fields), platform)
		if err != nil {
			t.Fatal(err)
		}
	}
	return fields
}

func TestFaceApplyQueryAndCallback(t *testing.T) {
	merchant, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	platform, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const order = "HFACE_123"
	const idNo = "123456789000000000"
	const name = "测试姓名"
	for _, algorithm := range []string{"2", "3"} {
		t.Run(algorithm, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var fields, data map[string]string
				if r.URL.Path != "/user" || r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&fields) != nil ||
					json.Unmarshal([]byte(fields["data"]), &data) != nil || data["mch_order_no"] != order || fields["version"] != "1.0" ||
					fields["sign_type"] != algorithm || fields["mch_no"] != "merchant" {
					t.Error("核身请求地址、信封或订单不符合协议")
					return
				}
				payload := FastpaySignString(fields)
				if algorithm == "3" {
					digest := sha512.Sum512([]byte(payload))
					sig, err := base64.StdEncoding.DecodeString(fields["sign"])
					if err != nil || rsa.VerifyPKCS1v15(&merchant.PublicKey, crypto.SHA512, digest[:], sig) != nil {
						t.Error("RSA2 请求未通过平台验签")
					}
				} else if !RsaVerifyMD5(payload, fields["sign"], &merchant.PublicKey) {
					t.Error("RSA 请求未通过平台验签")
				}
				switch fields["method"] {
				case MethodFaceApply:
					key, err := RsaDecryptPKCS1(fields["sec_key"], platform)
					gotName, nameErr := AesECBDecrypt(data["name"], key)
					gotID, idErr := AesECBDecrypt(data["id_no"], key)
					if err != nil || nameErr != nil || idErr != nil || gotName != name || gotID != idNo || data["from"] != "app" ||
						data["return_url"] != "https://shop.fixture.invalid/return" || data["callback_url"] != "https://shop.fixture.invalid/notify" {
						t.Error("核身申请的实名加密或回调字段有误")
					}
				case MethodFaceQuery:
					if len(data) != 1 || fields["sec_key"] != "" {
						t.Error("查证仅需原申请单号")
					}
				default:
					t.Error("未识别的核身方法")
				}
				_ = json.NewEncoder(w).Encode(faceFixtureEnvelope(t, platform, order, "merchant", "", algorithm, "100", "0"))
			}))
			defer srv.Close()
			base := &FastpayClient{MchNo: "merchant", priv: merchant, platformPub: &platform.PublicKey, baseURL: srv.URL, httpClient: srv.Client()}
			client, err := base.WithSignType(algorithm)
			if err != nil {
				t.Fatal(err)
			}
			app, err := client.FaceApply(context.Background(), FaceApplyRequest{OrderNo: order, Name: name, IDNo: idNo, Source: "app",
				ReturnURL: "https://shop.fixture.invalid/return", CallbackURL: "https://shop.fixture.invalid/notify"})
			if err != nil || app.FaceURL == "" || app.OrderNo != order {
				t.Fatalf("申请失败 %v", err)
			}
			result, err := client.FaceQuery(context.Background(), order)
			if err != nil || !result.Usable() || result.FaceTrxNo != app.FaceTrxNo {
				t.Fatalf("查证失败 %v", err)
			}
			for _, tc := range []struct {
				merchant, method, status, used string
				authenticated, usable          bool
			}{
				{"merchant", MethodFaceCallback, "100", "0", true, true},
				{"merchant", MethodFaceCallback, "100", "1", true, false},
				{"merchant", MethodFaceCallback, "101", "0", true, false},
				{"merchant", MethodFaceCallback, "102", "0", true, false},
				{"merchant", MethodFaceCallback, "107", "0", false, false},
				{"merchant", MethodFaceCallback, "108", "0", false, false},
				{"other", MethodFaceCallback, "100", "0", false, false},
				{"merchant", "fastPay.notify", "100", "0", false, false},
			} {
				body, _ := json.Marshal(faceFixtureEnvelope(t, platform, order, tc.merchant, tc.method, algorithm, tc.status, tc.used))
				got, err := client.VerifyFaceCallback(body)
				if (err == nil) != tc.authenticated || (got != nil && got.Usable()) != tc.usable {
					t.Errorf("核身通知的归属或可用状态不符 %+v", tc)
				}
			}
			fields := faceFixtureEnvelope(t, platform, order, "merchant", MethodFaceCallback, algorithm, "100", "0")
			fields["biz_msg"] = "tampered"
			bad, _ := json.Marshal(fields)
			if _, err := client.VerifyFaceCallback(bad); err == nil {
				t.Fatal("接受了被改动的核身通知")
			}
		})
	}
}
