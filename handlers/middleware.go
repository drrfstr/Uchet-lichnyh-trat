package handlers

import (
	"fmt"
	"net/http"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (rec *statusRecorder) WriteHeader(status int) {
	rec.status = status
	rec.ResponseWriter.WriteHeader(status)
}

func LogRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()

		next.ServeHTTP(rec, r)

		fmt.Printf("%s %s %d %s\n", r.Method, r.URL.Path, rec.status, time.Since(start))
	})
}

func RecoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				fmt.Printf("паника при %s %s: %v\n", r.Method, r.URL.Path, p)
				renderServerError(w, nil)
			}
		}()

		next.ServeHTTP(w, r)
	})
}

func (h *Handler) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session_id")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		sessionsMu.RLock()
		sess, exists := sessions[cookie.Value]
		sessionsMu.RUnlock()

		if !exists || time.Now().After(sess.ExpiresAt) {
			if exists {
				sessionsMu.Lock()
				delete(sessions, cookie.Value)
				sessionsMu.Unlock()
			}
			
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		next(w, r)
	}
}

func getUserID(r *http.Request) int {
	cookie, err := r.Cookie("session_id")
	if err != nil {
		return 0
	}
	sessionsMu.RLock()
	defer sessionsMu.RUnlock()
	
	sess, exists := sessions[cookie.Value]
	if !exists || time.Now().After(sess.ExpiresAt) {
		return 0
	}
	return sess.UserID
}