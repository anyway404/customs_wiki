package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireOwnOrigin(t *testing.T) {
	handler := requireOwnOrigin("127.0.0.1:8090", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		name   string
		method string
		host   string
		origin string
		want   int
	}{
		{"App selbst", http.MethodPost, "127.0.0.1:8090", "http://127.0.0.1:8090", http.StatusOK},
		{"App ueber localhost", http.MethodPost, "localhost:8090", "http://localhost:8090", http.StatusOK},
		{"Lesen ohne Origin", http.MethodGet, "127.0.0.1:8090", "", http.StatusOK},
		{"Programm ohne Browser", http.MethodPost, "127.0.0.1:8090", "", http.StatusOK},
		{"fremde Seite aendert", http.MethodPost, "127.0.0.1:8090", "https://example.com", http.StatusForbidden},
		{"fremde Seite, anderer Port", http.MethodDelete, "127.0.0.1:8090", "http://127.0.0.1:9999", http.StatusForbidden},
		{"DNS-Rebinding liest", http.MethodGet, "boese.example:8090", "", http.StatusForbidden},
	}
	for _, c := range cases {
		request := httptest.NewRequest(c.method, "/api/publish/restore", nil)
		request.Host = c.host
		if c.origin != "" {
			request.Header.Set("Origin", c.origin)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != c.want {
			t.Errorf("%s: status %d; want %d", c.name, recorder.Code, c.want)
		}
	}
}
