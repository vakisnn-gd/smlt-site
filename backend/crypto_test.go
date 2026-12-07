package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLogoutRevokesPresentedSessions(t *testing.T) {
	originalKey := jwtSecret
	jwtSecret = []byte("test signing key for logout")
	t.Cleanup(func() { jwtSecret = originalKey })

	newSession := func() string {
		t.Helper()
		token, err := generateToken()
		if err != nil {
			t.Fatal(err)
		}
		if !validateToken(token) {
			t.Fatal("new session should be valid")
		}
		t.Cleanup(func() { revokeToken(token) })
		return token
	}

	cookieToken, bearerToken, unrelatedToken := newSession(), newSession(), newSession()
	req := httptest.NewRequest(http.MethodPost, "/api/logout", nil)
	req.AddCookie(&http.Cookie{Name: "smlt_session", Value: cookieToken})
	req.Header.Set("Authorization", "Bearer "+bearerToken)
	res := httptest.NewRecorder()
	handleLogout(res, req)

	if validateToken(cookieToken) || validateToken(bearerToken) {
		t.Fatal("logout left a presented session valid")
	}
	if !validateToken(unrelatedToken) {
		t.Fatal("logout revoked an unrelated session")
	}
	cookies := res.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "smlt_session" || cookies[0].MaxAge >= 0 {
		t.Fatal("logout should expire the session cookie")
	}
}
