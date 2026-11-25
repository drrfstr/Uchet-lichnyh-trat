package models

import (
	"time"
)

const DateLayout = "2006-01-02"

type Expense struct {
	ID           int       `json:"id"`
	Amount       int       `json:"amount"`
	Description  string    `json:"description"`
	Date         time.Time `json:"date"`
	CategoryID   int       `json:"category_id"`
	CategoryName string    `json:"category_name"`
	UserID       int       `json:"user_id"`
}
