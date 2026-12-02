package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"sync"
	"time"
)

type Session struct {
	UserID    int
	ExpiresAt time.Time
}

var (
	sessions   = make(map[string]Session)
	sessionsMu sync.RWMutex
)

func (h *Handler) sessionKey(token string) string {
	mac := hmac.New(sha256.New, h.sessionSecret)
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

func (h *Handler) CleanExpiredSessions(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			removeExpiredSessions(time.Now())
		}
	}
}

func removeExpiredSessions(now time.Time) int {
	sessionsMu.Lock()
	defer sessionsMu.Unlock()

	removed := 0
	for key, sess := range sessions {
		if now.After(sess.ExpiresAt) {
			delete(sessions, key)
			removed++
		}
	}

	if removed > 0 {
		log.Println("убрал просроченных сессий:", removed)
	}

	return removed
}
