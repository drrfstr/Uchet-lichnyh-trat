package handlers

import (
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"project/models"
	"project/repository"
	"project/templates"
)

var pages = map[string]*template.Template{
	"index":       template.Must(template.ParseFS(templates.FS, "layout.html", "index.html")),
	"about":       template.Must(template.ParseFS(templates.FS, "layout.html", "about.html")),
	"edit":        template.Must(template.ParseFS(templates.FS, "layout.html", "edit.html")),
	"register":    template.Must(template.ParseFS(templates.FS, "layout.html", "register.html")),
	"login":       template.Must(template.ParseFS(templates.FS, "layout.html", "login.html")),
	"stats":       template.Must(template.ParseFS(templates.FS, "layout.html", "stats.html")),
	"notFound":    template.Must(template.ParseFS(templates.FS, "layout.html", "404.html")),
	"serverError": template.Must(template.ParseFS(templates.FS, "layout.html", "500.html")),
}

type Handler struct {
	db *repository.ExpenseRepository
}

func NewHandler(repo *repository.ExpenseRepository) *Handler {
	return &Handler{db: repo}
}

func renderNotFound(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNotFound)
	err := pages["notFound"].ExecuteTemplate(w, "layout", map[string]any{"Title": "Не найдено"})
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func renderServerError(w http.ResponseWriter, err error) {
	if err != nil {
		fmt.Printf("обработчик: %s\n", err)
	}

	w.WriteHeader(http.StatusInternalServerError)
	tplErr := pages["serverError"].ExecuteTemplate(w, "layout", map[string]any{"Title": "Ошибка"})
	if tplErr != nil {
		fmt.Printf("ExecuteTemplate error: %s", tplErr)
	}
}

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		renderNotFound(w)
		return
	}

	categories, err := h.db.GetAllCategories()
	if err != nil {
		renderServerError(w, err)
		return
	}

	h.renderIndexPage(w, r, categories, expenseForm{}, "")
}

func (h *Handler) renderIndexPage(w http.ResponseWriter, r *http.Request, categories []models.Category, form expenseForm, formError string) {
	userID := getUserID(r)

	user, err := h.db.GetUserByID(userID)
	if err != nil {
		renderServerError(w, err)
		return
	}

	categoryStr := r.URL.Query().Get("category")
	dateFrom := r.URL.Query().Get("from")
	dateTo := r.URL.Query().Get("to")

	var categoryID int = 0
	if categoryStr != "" {
		if cid, err := strconv.Atoi(categoryStr); err == nil {
			categoryID = cid
		}
	}

	expenses, err := h.db.GetAllFiltered(categoryID, dateFrom, dateTo, userID)
	if err != nil {
		renderServerError(w, err)
		return
	}

	data := map[string]any{
		"Title":           "МОИ ТРАТЫ",
		"Expenses":        expenses,
		"Categories":      categories,
		"CurrentCategory": categoryID,
		"CurrentFrom":     dateFrom,
		"CurrentTo":       dateTo,
		"User":            user,
		"Form":            form,
		"Error":           formError,
	}

	if formError != "" {
		w.WriteHeader(http.StatusBadRequest)
	}

	err = pages["index"].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func (h *Handler) About(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{
		"Title": "О программе",
	}
	err := pages["about"].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func PingHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "pong")
}

func (h *Handler) AddExpense(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	categories, err := h.db.GetAllCategories()
	if err != nil {
		renderServerError(w, err)
		return
	}

	form, formError := parseExpenseForm(r, categories)
	if formError != "" {
		h.renderIndexPage(w, r, categories, form, formError)
		return
	}

	expense := form.toExpense()
	expense.UserID = getUserID(r)

	_, err = h.db.CreateExpense(expense)
	if err != nil {
		renderServerError(w, err)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) ExpenseRoutes(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	switch {
	case strings.HasSuffix(path, "/edit") && r.Method == http.MethodPost:
		h.UpdateExpense(w, r)
	case strings.HasSuffix(path, "/delete") && r.Method == http.MethodPost:
		h.DeleteExpense(w, r)
	case r.Method == http.MethodGet:
		h.EditForm(w, r)
	default:
		http.Error(w, "метод не поддерживается", http.StatusMethodNotAllowed)
	}
}

func renderEditPage(w http.ResponseWriter, id int, categories []models.Category, form expenseForm, formError string) {
	data := map[string]any{
		"Title":      "Редактирование траты",
		"ID":         id,
		"Categories": categories,
		"Form":       form,
		"Error":      formError,
	}

	if formError != "" {
		w.WriteHeader(http.StatusBadRequest)
	}

	err := pages["edit"].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func (h *Handler) EditForm(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDFromPath(r.URL.Path, "/expenses/")

	userID := getUserID(r)

	if err != nil {
		http.Error(w, "неверный id", http.StatusBadRequest)
		return
	}

	expense, err := h.db.GetByID(id, userID)
	if err != nil {
		fmt.Printf("получение траты %d: %s\n", id, err)
		renderNotFound(w)
		return
	}

	categories, err := h.db.GetAllCategories()
	if err != nil {
		renderServerError(w, err)
		return
	}

	renderEditPage(w, id, categories, expenseFormFromExpense(expense), "")
}

func (h *Handler) UpdateExpense(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDFromPath(r.URL.Path, "/expenses/")
	userID := getUserID(r)

	if err != nil {
		http.Error(w, "неверный id", http.StatusBadRequest)
		return
	}

	categories, err := h.db.GetAllCategories()
	if err != nil {
		renderServerError(w, err)
		return
	}

	form, formError := parseExpenseForm(r, categories)
	if formError != "" {
		renderEditPage(w, id, categories, form, formError)
		return
	}

	upd := form.toExpense()
	upd.ID = id
	upd.UserID = userID

	err = h.db.Update(upd)
	if err != nil {
		fmt.Printf("обновление траты %d: %s\n", id, err)
		renderNotFound(w)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) DeleteExpense(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDFromPath(r.URL.Path, "/expenses/")
	userID := getUserID(r)
	if err != nil {
		http.Error(w, "неверный id", http.StatusBadRequest)
		return
	}

	err = h.db.Delete(id, userID)
	if err != nil {
		fmt.Printf("удаление траты %d: %s\n", id, err)
		renderNotFound(w)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func parseIDFromPath(path, prefix string) (int, error) {
	raw := strings.TrimPrefix(path, prefix)
	if i := strings.Index(raw, "/"); i != -1 {
		raw = raw[:i]
	}
	return strconv.Atoi(raw)
}

func (h *Handler) StatsPage(w http.ResponseWriter, r *http.Request) {
	userID := getUserID(r)
	user, err := h.db.GetUserByID(userID)
	if err != nil {
		renderServerError(w, err)
		return
	}

	data := map[string]any{
		"Title": "Статистика",
		"User":  user,
	}

	err = pages["stats"].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}
