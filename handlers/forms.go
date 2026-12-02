package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"project/models"
)

const (
	maxDescriptionLen = 200
	maxExpenseAmount  = 1_000_000_000
)

type expenseForm struct {
	Amount      string
	Description string
	Date        string
	CategoryID  int
}

func expenseFormFromExpense(e models.Expense) expenseForm {
	return expenseForm{
		Amount:      strconv.Itoa(e.Amount),
		Description: e.Description,
		Date:        e.Date.Format(models.DateLayout),
		CategoryID:  e.CategoryID,
	}
}

func (f expenseForm) toExpense() models.Expense {
	amount, _ := strconv.Atoi(f.Amount)
	date, _ := time.Parse(models.DateLayout, f.Date)

	return models.Expense{
		Amount:      amount,
		Description: f.Description,
		Date:        date,
		CategoryID:  f.CategoryID,
	}
}

func hasCategory(categories []models.Category, id int) bool {
	for _, c := range categories {
		if c.ID == id {
			return true
		}
	}
	return false
}

func parseExpenseForm(r *http.Request, categories []models.Category) (expenseForm, []string) {
	form := expenseForm{
		Amount:      strings.TrimSpace(r.FormValue("amount")),
		Description: strings.TrimSpace(r.FormValue("description")),
		Date:        strings.TrimSpace(r.FormValue("date")),
	}

	problems := []string{}

	amount, err := strconv.Atoi(form.Amount)
	switch {
	case err != nil:
		problems = append(problems, "сумма должна быть числом")
	case amount <= 0:
		problems = append(problems, "сумма должна быть больше нуля")
	case amount > maxExpenseAmount:
		problems = append(problems, fmt.Sprintf("слишком большая сумма, максимум %d", maxExpenseAmount))
	}

	if form.Description == "" {
		problems = append(problems, "нужно описание траты")
	} else if len([]rune(form.Description)) > maxDescriptionLen {
		problems = append(problems, fmt.Sprintf("описание не длиннее %d символов", maxDescriptionLen))
	}

	if _, err := time.Parse(models.DateLayout, form.Date); err != nil {
		problems = append(problems, "дата должна быть в формате 2026-12-31")
	}

	categoryID, err := strconv.Atoi(r.FormValue("category_id"))
	switch {
	case err != nil:
		problems = append(problems, "нужно выбрать категорию")
	case !hasCategory(categories, categoryID):
		problems = append(problems, "такой категории нет в списке")
	default:
		form.CategoryID = categoryID
	}

	return form, problems
}
