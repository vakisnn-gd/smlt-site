package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCorsMiddlewareRejectsDisallowedMutationOrigins(t *testing.T) {
	old := allowedOrigin
	allowedOrigin = "https://smlt.lol"
	t.Cleanup(func() { allowedOrigin = old })

	for _, tc := range []struct {
		name       string
		method     string
		origin     string
		wantStatus int
		wantCall   bool
	}{
		{name: "reject cross-origin post", method: http.MethodPost, origin: "https://evil.smlt.lol", wantStatus: http.StatusForbidden},
		{name: "allow configured post", method: http.MethodPost, origin: "https://smlt.lol", wantStatus: http.StatusOK, wantCall: true},
		{name: "allow originless api post", method: http.MethodPost, wantStatus: http.StatusOK, wantCall: true},
		{name: "allow cross-origin read without CORS access", method: http.MethodGet, origin: "https://evil.smlt.lol", wantStatus: http.StatusOK, wantCall: true},
		{name: "reject cross-origin preflight", method: http.MethodOptions, origin: "https://evil.smlt.lol", wantStatus: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			handler := corsMiddleware(func(http.ResponseWriter, *http.Request) { called = true })
			req := httptest.NewRequest(tc.method, "/api/events", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			res := httptest.NewRecorder()
			handler(res, req)
			if res.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", res.Code, tc.wantStatus)
			}
			if called != tc.wantCall {
				t.Fatalf("handler called = %v, want %v", called, tc.wantCall)
			}
		})
	}
}
