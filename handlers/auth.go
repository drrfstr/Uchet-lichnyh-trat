package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"project/models"
	"project/repository"

	"golang.org/x/crypto/bcrypt"
	"time"

	"crypto/rand"
	"encoding/hex"
)

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func parseUserForm(r *http.Request) (name string, email string, password string, formError string) {
	name = strings.TrimSpace(r.FormValue("name"))
	email = strings.TrimSpace(r.FormValue("email"))
	password = r.FormValue("password")

	switch {
	case name == "":
		formError = "нужно имя"
	case email == "":
		formError = "нужен email"
	case password == "":
		formError = "нужен пароль"
	}

	return name, email, password, formError
}

func parseLoginForm(r *http.Request) (email string, password string, formError string) {
	email = strings.TrimSpace(r.FormValue("email"))
	password = r.FormValue("password")

	switch {
	case email == "":
		formError = "нужен email"
	case password == "":
		formError = "нужен пароль"
	}

	return email, password, formError
}

func (h *Handler) renderAuthPage(w http.ResponseWriter, r *http.Request, page string, title string, section string, name string, email string, status int, formError string) {
	data := h.pageData(r, title, section)
	data["Name"] = name
	data["Email"] = email
	data["Error"] = formError

	if status != 0 {
		w.WriteHeader(status)
	}

	err := pages[page].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func (h *Handler) RegisterHandler(w http.ResponseWriter, r *http.Request) {

	if r.Method != http.MethodPost {
		h.renderAuthPage(w, r, "register", "Регистрация", "register", "", "", 0, "")
		return
	}

	name, email, password, formError := parseUserForm(r)
	if formError != "" {
		h.renderAuthPage(w, r, "register", "Регистрация", "register", name, email, http.StatusBadRequest, formError)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		h.renderAuthPage(w, r, "register", "Регистрация", "register", name, email, http.StatusInternalServerError, "не получилось сохранить пользователя")
		return
	}

	err = h.db.CreateUser(models.User{
		Name:         name,
		Email:        email,
		PasswordHash: string(hash),
	})
	if err != nil {
		if isUniqueViolation(err) {
			h.renderAuthPage(w, r, "register", "Регистрация", "register", name, email, http.StatusConflict, "пользователь с таким именем или email уже есть")
			return
		}
		fmt.Printf("запись пользователя: %s\n", err)
		h.renderAuthPage(w, r, "register", "Регистрация", "register", name, email, http.StatusInternalServerError, "не получилось сохранить пользователя")
		return
	}

	http.Redirect(w, r, "/login", http.StatusSeeOther)

}

func (h *Handler) LoginHandler(w http.ResponseWriter, r *http.Request) {

	if r.Method != http.MethodPost {
		h.renderAuthPage(w, r, "login", "Вход", "login", "", "", 0, "")
		return
	}

	email, password, formError := parseLoginForm(r)
	if formError != "" {
		h.renderAuthPage(w, r, "login", "Вход", "login", "", email, http.StatusBadRequest, formError)
		return
	}

	u, err := h.db.GetUserByEmail(email)
	if errors.Is(err, repository.ErrUserNotFound) {
		h.renderAuthPage(w, r, "login", "Вход", "login", "", email, http.StatusUnauthorized, "неверный email или пароль")
		return
	}
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password))
	if err != nil {
		h.renderAuthPage(w, r, "login", "Вход", "login", "", email, http.StatusUnauthorized, "неверный email или пароль")
		return
	}

	// делаем куки
	b := make([]byte, 32)
	_, err = rand.Read(b)
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}
	sessionID := hex.EncodeToString(b)

	sessionsMu.Lock()
	sessions[h.sessionKey(sessionID)] = Session{
		UserID:    u.ID,
		ExpiresAt: time.Now().Add(h.sessionLifetime),
	}
	sessionsMu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    sessionID,
		HttpOnly: true,
		Path:     "/",
		MaxAge:   int(h.sessionLifetime.Seconds()),
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) LogoutHandler(w http.ResponseWriter, r *http.Request) {

	cookie, err := r.Cookie("session_id")
	if err == nil {

		sessionsMu.Lock()
		delete(sessions, h.sessionKey(cookie.Value))
		sessionsMu.Unlock()
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session_id",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
