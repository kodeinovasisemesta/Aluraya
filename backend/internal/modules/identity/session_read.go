package identity

import (
	"crypto/subtle"
	"net/http"
)

// SessionRead binds background requests to the tab's initial sign-in. A
// different session cookie after a role switch must not refresh an old tab.
func (s *Service) SessionRead(next http.Handler) http.Handler {
	return s.Require("")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PrincipalFromContext(r.Context())
		if !ok || subtle.ConstantTimeCompare([]byte(s.csrf(p.token)), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
			failure(w, r, 403, "SESSION_CHANGED", "Sesi berubah. Muat ulang halaman untuk melihat tugas.")
			return
		}
		next.ServeHTTP(w, r)
	}))
}
