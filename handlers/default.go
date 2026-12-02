package handlers

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"project/models"
	"project/repository"
	"project/templates"
)

var pageFuncs = template.FuncMap{
	"money": money,
}

func parsePage(name string, files ...string) *template.Template {
	return template.Must(template.New(name).Funcs(pageFuncs).ParseFS(templates.FS, files...))
}

var pages = map[string]*template.Template{
	"index":       parsePage("index", "layout.html", "index.html"),
	"about":       parsePage("about", "layout.html", "about.html"),
	"edit":        parsePage("edit", "layout.html", "edit.html"),
	"register":    parsePage("register", "layout.html", "register.html"),
	"login":       parsePage("login", "layout.html", "login.html"),
	"stats":       parsePage("stats", "layout.html", "stats.html"),
	"notFound":    parsePage("notFound", "layout.html", "404.html"),
	"serverError": parsePage("serverError", "layout.html", "500.html"),
	"badRequest":  parsePage("badRequest", "layout.html", "400.html"),
	"methodNot":   parsePage("methodNot", "layout.html", "405.html"),
}

func money(amount int) string {
	sign := ""
	if amount < 0 {
		sign = "-"
		amount = -amount
	}

	digits := strconv.Itoa(amount)

	groups := []string{}
	for len(digits) > 3 {
		groups = append([]string{digits[len(digits)-3:]}, groups...)
		digits = digits[:len(digits)-3]
	}
	groups = append([]string{digits}, groups...)

	return sign + strings.Join(groups, " ")
}

type Handler struct {
	db              *repository.ExpenseRepository
	sessionSecret   []byte
	sessionLifetime time.Duration
}

func NewHandler(repo *repository.ExpenseRepository, secret string, lifetime time.Duration) *Handler {
	return &Handler{db: repo, sessionSecret: []byte(secret), sessionLifetime: lifetime}
}

func (h *Handler) pageData(r *http.Request, title string, section string) map[string]any {
	data := map[string]any{
		"Title":       title,
		"Section":     section,
		"User":        models.User{},
		"ExportURL":   exportURL(r),
		"FilterQuery": filterQuery(r),
	}

	if userID := h.getUserID(r); userID != 0 {
		if user, err := h.db.GetUserByID(userID); err == nil {
			data["User"] = user
		}
	}

	return data
}

func exportURL(r *http.Request) string {
	return withFilter("/export", r)
}

func listURL(r *http.Request) string {
	return withFilter("/", r)
}

func withFilter(path string, r *http.Request) string {
	query := filterValues(r)

	if len(query) == 0 {
		return path
	}

	return path + "?" + query.Encode()
}

func filterQuery(r *http.Request) string {
	query := filterValues(r)

	if len(query) == 0 {
		return ""
	}

	return "?" + query.Encode()
}

func filterValues(r *http.Request) url.Values {
	categoryID, dateFrom, dateTo, _ := parseFilter(r)

	query := url.Values{}
	if categoryID != 0 {
		query.Set("category", strconv.Itoa(categoryID))
	}
	if dateFrom != "" {
		query.Set("from", dateFrom)
	}
	if dateTo != "" {
		query.Set("to", dateTo)
	}

	return query
}

const filterDateMessage = "дата в фильтре должна быть в формате 2026-12-31"

func validDate(value string) bool {
	_, err := time.Parse(models.DateLayout, value)
	return err == nil
}

func parseFilter(r *http.Request) (categoryID int, dateFrom string, dateTo string, filterError string) {
	dateFrom = r.FormValue("from")
	dateTo = r.FormValue("to")

	if dateFrom != "" && !validDate(dateFrom) {
		dateFrom = ""
		filterError = filterDateMessage
	}

	if dateTo != "" && !validDate(dateTo) {
		dateTo = ""
		filterError = filterDateMessage
	}

	categoryStr := r.FormValue("category")
	if categoryStr != "" {
		if cid, err := strconv.Atoi(categoryStr); err == nil {
			categoryID = cid
		}
	}

	return categoryID, dateFrom, dateTo, filterError
}

func (h *Handler) renderNotFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	err := pages["notFound"].ExecuteTemplate(w, "layout", h.pageData(r, "Страница не найдена", ""))
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func (h *Handler) renderServerError(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		fmt.Printf("обработчик: %s\n", err)
	}

	w.WriteHeader(http.StatusInternalServerError)
	tplErr := pages["serverError"].ExecuteTemplate(w, "layout", h.pageData(r, "Внутренняя ошибка", ""))
	if tplErr != nil {
		fmt.Printf("ExecuteTemplate error: %s", tplErr)
	}
}

func (h *Handler) renderBadRequest(w http.ResponseWriter, r *http.Request, problem string) {
	data := h.pageData(r, "Неверный запрос", "")
	data["Problem"] = problem

	w.WriteHeader(http.StatusBadRequest)
	err := pages["badRequest"].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func (h *Handler) renderMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	data := h.pageData(r, "Метод не поддерживается", "")
	data["Method"] = r.Method

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusMethodNotAllowed)
	err := pages["methodNot"].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	categories, err := h.db.GetAllCategories()
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	h.renderIndexPage(w, r, categories, expenseForm{}, nil)
}

func (h *Handler) renderIndexPage(w http.ResponseWriter, r *http.Request, categories []models.Category, form expenseForm, problems []string) {
	userID := h.getUserID(r)

	categoryID, dateFrom, dateTo, filterError := parseFilter(r)

	if filterError != "" {
		problems = append(problems, filterError)
	}

	expenses, err := h.db.GetAllFiltered(categoryID, dateFrom, dateTo, userID)
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	if form.Date == "" {
		form.Date = time.Now().Format(models.DateLayout)
	}

	data := h.pageData(r, "Список трат", "list")
	data["Expenses"] = expenses
	data["Categories"] = categories
	data["CurrentCategory"] = categoryID
	data["CurrentFrom"] = dateFrom
	data["CurrentTo"] = dateTo
	data["Form"] = form
	data["Errors"] = problems

	if len(problems) > 0 {
		w.WriteHeader(http.StatusBadRequest)
	}

	err = pages["index"].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func (h *Handler) About(w http.ResponseWriter, r *http.Request) {
	data := h.pageData(r, "О программе", "about")
	err := pages["about"].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func PingHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "pong")
}

func (h *Handler) AddExpense(w http.ResponseWriter, r *http.Request) {
	categories, err := h.db.GetAllCategories()
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	form, problems := parseExpenseForm(r, categories)
	if len(problems) > 0 {
		h.renderIndexPage(w, r, categories, form, problems)
		return
	}

	expense := form.toExpense()
	expense.UserID = h.getUserID(r)

	_, err = h.db.CreateExpense(expense)
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	http.Redirect(w, r, listURL(r), http.StatusSeeOther)
}

func expenseID(r *http.Request) (int, error) {
	return strconv.Atoi(r.PathValue("id"))
}

func (h *Handler) renderEditPage(w http.ResponseWriter, r *http.Request, id int, categories []models.Category, form expenseForm, problems []string) {
	categoryID, dateFrom, dateTo, filterError := parseFilter(r)
	if filterError != "" {
		problems = append(problems, filterError)
	}

	data := h.pageData(r, "Редактирование траты", "list")
	data["ID"] = id
	data["Categories"] = categories
	data["CurrentCategory"] = categoryID
	data["CurrentFrom"] = dateFrom
	data["CurrentTo"] = dateTo
	data["Form"] = form
	data["Errors"] = problems

	if len(problems) > 0 {
		w.WriteHeader(http.StatusBadRequest)
	}

	err := pages["edit"].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}

func (h *Handler) EditForm(w http.ResponseWriter, r *http.Request) {
	id, err := expenseID(r)

	userID := h.getUserID(r)

	if err != nil {
		h.renderBadRequest(w, r, "id траты в адресе должен быть числом")
		return
	}

	expense, err := h.db.GetByID(id, userID)
	if errors.Is(err, repository.ErrExpenseNotFound) {
		h.renderNotFound(w, r)
		return
	}
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	categories, err := h.db.GetAllCategories()
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	h.renderEditPage(w, r, id, categories, expenseFormFromExpense(expense), nil)
}

func (h *Handler) UpdateExpense(w http.ResponseWriter, r *http.Request) {
	id, err := expenseID(r)
	userID := h.getUserID(r)

	if err != nil {
		h.renderBadRequest(w, r, "id траты в адресе должен быть числом")
		return
	}

	categories, err := h.db.GetAllCategories()
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	form, problems := parseExpenseForm(r, categories)
	if len(problems) > 0 {
		h.renderEditPage(w, r, id, categories, form, problems)
		return
	}

	upd := form.toExpense()
	upd.ID = id
	upd.UserID = userID

	err = h.db.Update(upd)
	if errors.Is(err, repository.ErrExpenseNotFound) {
		h.renderNotFound(w, r)
		return
	}
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	http.Redirect(w, r, listURL(r), http.StatusSeeOther)
}

func (h *Handler) DeleteExpense(w http.ResponseWriter, r *http.Request) {
	id, err := expenseID(r)
	userID := h.getUserID(r)
	if err != nil {
		h.renderBadRequest(w, r, "id траты в адресе должен быть числом")
		return
	}

	err = h.db.Delete(id, userID)
	if errors.Is(err, repository.ErrExpenseNotFound) {
		h.renderNotFound(w, r)
		return
	}
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	http.Redirect(w, r, listURL(r), http.StatusSeeOther)
}

func (h *Handler) StatsPage(w http.ResponseWriter, r *http.Request) {
	data := h.pageData(r, "Статистика", "stats")

	err := pages["stats"].ExecuteTemplate(w, "layout", data)
	if err != nil {
		fmt.Printf("ExecuteTemplate error: %s", err)
	}
}
