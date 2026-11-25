package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"project/models"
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

func parseExpenseForm(r *http.Request, categories []models.Category) (expenseForm, string) {
	form := expenseForm{
		Amount:      strings.TrimSpace(r.FormValue("amount")),
		Description: strings.TrimSpace(r.FormValue("description")),
		Date:        strings.TrimSpace(r.FormValue("date")),
	}

	message := ""
	fail := func(text string) {
		if message == "" {
			message = text
		}
	}

	amount, err := strconv.Atoi(form.Amount)
	if err != nil {
		fail("сумма должна быть числом")
	} else if amount <= 0 {
		fail("сумма должна быть больше нуля")
	}

	if form.Description == "" {
		fail("нужно описание траты")
	}

	if _, err := time.Parse(models.DateLayout, form.Date); err != nil {
		fail("дата должна быть в формате 2026-12-31")
	}

	categoryID, err := strconv.Atoi(r.FormValue("category_id"))
	if err != nil {
		fail("нужно выбрать категорию")
	} else if !hasCategory(categories, categoryID) {
		fail("такой категории нет в списке")
	} else {
		form.CategoryID = categoryID
	}

	return form, message
}
