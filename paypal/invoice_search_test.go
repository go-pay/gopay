package paypal

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/pkg/xhttp"
)

type invoiceSearchTransport struct {
	uri string
}

func (tr *invoiceSearchTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr.uri = req.URL.RequestURI()
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"items":[]}`)),
	}, nil
}

func TestInvoiceSearchPagination(t *testing.T) {
	for _, tc := range []struct {
		name          string
		page, size    int
		totalRequired bool
		query         string
	}{
		{"defaults", 0, 0, false, ""},
		{"page only", 2, 0, false, "?page=2"},
		{"size only", 0, 25, false, "?page_size=25"},
		{"total only", 0, 0, true, "?total_required=true"},
		{"page and total", 2, 0, true, "?page=2&total_required=true"},
		{"size and total", 0, 25, true, "?page_size=25&total_required=true"},
		{"page and size", 2, 25, false, "?page=2&page_size=25"},
		{"all", 2, 25, true, "?page=2&page_size=25&total_required=true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := &invoiceSearchTransport{}
			c := &Client{hc: xhttp.NewClient().SetTransport(tr), baseUrlSandbox: "https://example.com"}
			if _, err := c.InvoiceSearch(context.Background(), tc.page, tc.size, tc.totalRequired, gopay.BodyMap{}); err != nil {
				t.Fatal(err)
			}
			if want := searchInvoice + tc.query; tr.uri != want {
				t.Errorf("request URI = %q, want %q", tr.uri, want)
			}
		})
	}
}
