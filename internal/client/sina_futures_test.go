package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSinaFuturesClientParsesHistoryRow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Get("breed") != "IC2703" {
			t.Errorf("breed = %q", request.URL.Query().Get("breed"))
		}
		_, _ = w.Write([]byte(`<table><tr><td><div align="center">2026-12-03</div></td><td><div align="center">6399.800</div></td><td><div align="center">6330.000</div></td></tr></table>`))
	}))
	defer server.Close()
	quote, err := NewSinaFuturesClientWithBaseURL(server.URL, nil).FuturesQuote(context.Background(), "IC2703")
	if err != nil {
		t.Fatal(err)
	}
	if quote.Price != 6399.8 || quote.Source != "sina_history" || quote.QuoteAt.Format("2006-01-02") != "2026-12-03" {
		t.Fatalf("quote = %+v", quote)
	}
}

func TestSinaFuturesClientParsesIndexRow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Get("symbol") != "sh000905" {
			t.Errorf("symbol = %q", request.URL.Query().Get("symbol"))
		}
		_, _ = w.Write([]byte(`[{"day":"2026-12-03","open":"6557.336","close":"6594.307"}]`))
	}))
	defer server.Close()
	quote, err := NewSinaFuturesClientWithBaseURLs("https://example.invalid", server.URL, nil).IndexQuote(context.Background(), "000905")
	if err != nil {
		t.Fatal(err)
	}
	if quote.Price != 6594.307 || quote.Source != "sina_index" || quote.QuoteAt.Format("2006-01-02") != "2026-12-03" {
		t.Fatalf("quote = %+v", quote)
	}
}
