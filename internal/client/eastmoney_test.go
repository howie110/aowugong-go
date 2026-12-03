package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEastmoneyClientReadsFuturesQuote(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Get("secid") != "220.IC2703" {
			t.Errorf("secid = %q", request.URL.Query().Get("secid"))
		}
		_, _ = w.Write([]byte(`{"rc":0,"data":{"f43":63820,"f44":64612,"f45":63300,"f46":63300,"f47":32298,"f48":41369522840.0,"f57":"IC2703","f58":"中证500股指2703","f60":63380,"f86":1796361600,"f169":440,"f170":69}}`))
	}))
	defer server.Close()
	quote, err := NewEastmoneyClientWithBaseURL(server.URL, nil).FuturesQuote(context.Background(), "IC2703")
	if err != nil {
		t.Fatal(err)
	}
	if quote.Code != "IC2703" || quote.Price != 6382 || quote.PrevClose != 6338 || quote.Change != 4.4 || quote.PctChange != 0.69 {
		t.Fatalf("quote = %+v", quote)
	}
	if quote.QuoteAt.Location() != time.FixedZone("CST", 8*3600) && quote.QuoteAt.Location().String() != "Asia/Shanghai" {
		t.Errorf("quote location = %s", quote.QuoteAt.Location())
	}
}

func TestEastmoneyClientReadsIndexQuote(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Get("secid") != "1.000905" {
			t.Errorf("secid = %q", request.URL.Query().Get("secid"))
		}
		_, _ = w.Write([]byte(`{"rc":0,"data":{"f43":659518,"f57":"000905","f58":"中证500","f60":657284,"f86":1796361600,"f169":2234,"f170":34}}`))
	}))
	defer server.Close()
	quote, err := NewEastmoneyClientWithBaseURL(server.URL, nil).IndexQuote(context.Background(), "000905")
	if err != nil {
		t.Fatal(err)
	}
	if quote.Price != 6595.18 || quote.PrevClose != 6572.84 || quote.Change != 22.34 || quote.PctChange != 0.34 {
		t.Fatalf("quote = %+v", quote)
	}
}

func TestEastmoneyClientRejectsEmptyData(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"rc":0,"data":null}`))
	}))
	defer server.Close()
	if _, err := NewEastmoneyClientWithBaseURL(server.URL, nil).FuturesQuote(context.Background(), "IC2703"); err == nil {
		t.Fatal("expected error")
	}
}

func TestEastmoneyClientFallsBackToSecondHost(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("hijacker unavailable")
		}
		connection, _, err := hijacker.Hijack()
		if err == nil {
			_ = connection.Close()
		}
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"rc":0,"data":{"f43":63820,"f57":"IC2703","f58":"中证500股指2703","f60":63380,"f86":1796361600,"f169":440,"f170":69}}`))
	}))
	defer good.Close()
	quote, err := NewEastmoneyClientWithBaseURLs([]string{bad.URL, good.URL}, nil).FuturesQuote(context.Background(), "IC2703")
	if err != nil {
		t.Fatal(err)
	}
	if quote.Price != 6382 {
		t.Fatalf("quote = %+v", quote)
	}
}
