package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCFFEXClientReadsSettlement(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/202612/03/index.xml" {
			t.Errorf("path = %s", request.URL.Path)
		}
		_, _ = w.Write([]byte(`<dailydatas><dailydata><instrumentid>IC2703</instrumentid><settlementprice>6385.4</settlementprice></dailydata></dailydatas>`))
	}))
	defer server.Close()
	price, err := NewCFFEXClientWithBaseURL(server.URL, nil).Settlement(context.Background(), "IC2703", "2026-12-03")
	if err != nil {
		t.Fatal(err)
	}
	if price != 6385.4 {
		t.Fatalf("price = %v", price)
	}
}
