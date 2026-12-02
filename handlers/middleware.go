package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (rec *statusRecorder) WriteHeader(status int) {
	if rec.status == 0 {
		rec.status = status
		rec.ResponseWriter.WriteHeader(status)
	}
}

func (rec *statusRecorder) Write(data []byte) (int, error) {
	if rec.status == 0 {
		rec.WriteHeader(http.StatusOK)
	}

	return rec.ResponseWriter.Write(data)
}

func LogRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w}
		start := time.Now()

		next.ServeHTTP(rec, r)

		if rec.status == 0 {
			rec.status = http.StatusOK
		}

		fmt.Printf("%s %s %d %s\n", r.Method, r.URL.Path, rec.status, time.Since(start))
	})
}

type errorPageWriter struct {
	http.ResponseWriter
	handler  *Handler
	request  *http.Request
	started  bool
	rendered bool
}

func (p *errorPageWriter) WriteHeader(status int) {
	if p.started {
		return
	}
	p.started = true

	needPage := status == http.StatusMethodNotAllowed ||
		(status == http.StatusNotFound && !strings.HasPrefix(p.Header().Get("Content-Type"), "text/html"))

	if needPage {
		p.rendered = true

		if status == http.StatusNotFound {
			p.handler.renderNotFound(p.ResponseWriter, p.request)
		} else {
			p.handler.renderMethodNotAllowed(p.ResponseWriter, p.request)
		}

		return
	}

	p.ResponseWriter.WriteHeader(status)
}

func (p *errorPageWriter) Write(data []byte) (int, error) {
	if !p.started {
		p.WriteHeader(http.StatusOK)
	}

	if p.rendered {
		return len(data), nil
	}

	return p.ResponseWriter.Write(data)
}

func (h *Handler) ErrorPages(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&errorPageWriter{ResponseWriter: w, handler: h, request: r}, r)
	})
}

func (h *Handler) RecoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				fmt.Printf("паника при %s %s: %v\n", r.Method, r.URL.Path, p)
				h.renderServerError(w, r, nil)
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

		key := h.sessionKey(cookie.Value)

		sessionsMu.RLock()
		sess, exists := sessions[key]
		sessionsMu.RUnlock()

		if !exists || time.Now().After(sess.ExpiresAt) {
			if exists {
				sessionsMu.Lock()
				delete(sessions, key)
				sessionsMu.Unlock()
			}

			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		next(w, r)
	}
}

func (h *Handler) getUserID(r *http.Request) int {
	cookie, err := r.Cookie("session_id")
	if err != nil {
		return 0
	}
	sessionsMu.RLock()
	defer sessionsMu.RUnlock()

	sess, exists := sessions[h.sessionKey(cookie.Value)]
	if !exists || time.Now().After(sess.ExpiresAt) {
		return 0
	}
	return sess.UserID
}
