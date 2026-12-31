package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReject(t *testing.T) {
	for _, tc := range []struct {
		path, token string
		code        int
	}{
		{"/media/v1/images/edits", "wrong", 404},
		{"/media/v1/images/generations", "local-test", 404},
		{"/media/v1/images/edits", "local-test", 400},
		{"/media/v1/images/edits/check", "local-test", 401},
	} {
		b := &bridge{token: "local-test"}
		r := httptest.NewRequest("POST", tc.path, strings.NewReader("bad"))
		r.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		b.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
	}
}
