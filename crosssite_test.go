//-*- coding: utf-8 -*-

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProtectCrossSite(t *testing.T) {
	t.Parallel()
	h := protectCrossSite(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))

	tests := []struct {
		namn, method, target, host string
		header                     map[string]string
		ok                         bool
	}{
		{"egen sida POST", "POST", "/konton", "localhost:8090", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://localhost:8090"}, true},
		{"egen sida GET", "GET", "/konton?action=editform&lopnr=1", "localhost:8090", map[string]string{"Sec-Fetch-Site": "same-origin"}, true},
		{"adressfältet", "GET", "/quit", "127.0.0.1:8090", map[string]string{"Sec-Fetch-Site": "none"}, true},
		{"curl", "POST", "/konton", "localhost:8090", nil, true},
		{"länk till startsidan", "GET", "/", "localhost:8090", map[string]string{"Sec-Fetch-Site": "cross-site"}, true},
		{"IPv6", "GET", "/", "[::1]:8090", nil, true},

		{"annan sida POST", "POST", "/konton", "localhost:8090", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, false},
		{"annan port POST", "POST", "/konton", "localhost:8090", map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://localhost:3000"}, false},
		{"gammal webbläsare POST", "POST", "/konton", "localhost:8090", map[string]string{"Origin": "https://evil.example"}, false},
		{"annan sida GET med action", "GET", "/konton?action=radera&lopnr=1", "localhost:8090", map[string]string{"Sec-Fetch-Site": "cross-site"}, false},
		{"annan sida avslutar", "GET", "/quit", "localhost:8090", map[string]string{"Sec-Fetch-Site": "cross-site"}, false},
		{"startsidan med parametrar", "GET", "/?x=1", "localhost:8090", map[string]string{"Sec-Fetch-Site": "cross-site"}, false},
		{"gammal webbläsare GET", "GET", "/close", "localhost:8090", map[string]string{"Origin": "null"}, false},
		{"DNS rebinding", "GET", "/", "evil.example:8090", map[string]string{"Sec-Fetch-Site": "same-origin"}, false},
	}
	for _, tt := range tests {
		req := httptest.NewRequest(tt.method, tt.target, strings.NewReader(""))
		req.Host = tt.host
		for k, v := range tt.header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Code == http.StatusOK; got != tt.ok {
			t.Errorf("%s: status %d, vill ha ok=%v", tt.namn, rec.Code, tt.ok)
		}
		if tt.ok && rec.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s: X-Frame-Options saknas", tt.namn)
		}
	}
}
