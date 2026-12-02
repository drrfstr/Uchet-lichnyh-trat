package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"project/models"

	_ "modernc.org/sqlite"
)

var ErrExpenseNotFound = errors.New("трата не найдена")

type ExpenseRepository struct {
	db *sql.DB
}

func NewExpenseRepository(dbPath string) *ExpenseRepository {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatal("не удалось открыть базу:", err)
	}

	err = db.Ping()
	if err != nil {
		log.Fatal("база не отвечает:", err)
	}

	repo := &ExpenseRepository{db: db}

	err = repo.applyMigrations()
	if err != nil {
		log.Fatal("не удалось применить миграции: ", err)
	}

	return repo
}

func (r *ExpenseRepository) applyMigrations() error {
	_, err := r.db.Exec(`CREATE TABLE IF NOT EXISTS schema_version (
	name TEXT PRIMARY KEY,
	applied_at TEXT NOT NULL
)`)
	if err != nil {
		return err
	}

	applied, err := r.appliedVersions()
	if err != nil {
		return err
	}

	names, err := r.migrationNames()
	if err != nil {
		return err
	}

	for _, name := range names {
		if applied[name] {
			continue
		}

		content, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}

		err = r.applyMigration(name, string(content))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}

		log.Println("применил миграцию", name)
	}

	return nil
}

func (r *ExpenseRepository) migrationNames() ([]string, error) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return nil, err
	}

	names := []string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		names = append(names, entry.Name())
	}

	sort.Strings(names)

	if len(names) == 0 {
		return nil, errors.New("в папке миграций нет файлов")
	}

	return names, nil
}

func (r *ExpenseRepository) appliedVersions() (map[string]bool, error) {
	rows, err := r.db.Query("SELECT name FROM schema_version")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	applied := map[string]bool{}
	for rows.Next() {
		var name string
		err = rows.Scan(&name)
		if err != nil {
			return nil, err
		}
		applied[name] = true
	}

	return applied, rows.Err()
}

func (r *ExpenseRepository) applyMigration(name string, content string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(content)
	if err != nil {
		return err
	}

	_, err = tx.Exec("INSERT INTO schema_version (name, applied_at) VALUES (?, ?)", name, time.Now().Format(time.RFC3339))
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *ExpenseRepository) Close() {
	r.db.Close()
}

type rowScanner interface {
	Scan(dest ...any) error
}

const expenseColumns = `SELECT e.id, e.amount, e.description, e.date, e.category_id, COALESCE(c.name, '') AS category_name, e.user_id
	FROM expenses e
	LEFT JOIN categories c ON e.category_id = c.id`

func parseStoredDate(raw string) (time.Time, error) {
	layouts := []string{
		models.DateLayout,
		"2006-01-02 15:04:05 -0700 MST",
		time.RFC3339,
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("неизвестный формат даты: %s", raw)
}

func scanExpense(sc rowScanner) (models.Expense, error) {
	var e models.Expense
	var storedDate string

	err := sc.Scan(&e.ID, &e.Amount, &e.Description, &storedDate, &e.CategoryID, &e.CategoryName, &e.UserID)
	if err != nil {
		return models.Expense{}, err
	}

	e.Date, err = parseStoredDate(storedDate)
	if err != nil {
		return models.Expense{}, err
	}

	return e, nil
}

func scanExpenses(rows *sql.Rows) ([]models.Expense, error) {
	var expenses []models.Expense

	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			return nil, err
		}
		expenses = append(expenses, e)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return expenses, nil
}

func (r *ExpenseRepository) CreateExpense(e models.Expense) (int, error) {
	result, err := r.db.Exec(
		"INSERT INTO expenses (amount, description, date, category_id, user_id) VALUES (?, ?, ?, ?, ?)",
		e.Amount, e.Description, e.Date.Format(models.DateLayout), e.CategoryID, e.UserID,
	)
	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

func (r *ExpenseRepository) GetByID(id int, userID int) (models.Expense, error) {
	row := r.db.QueryRow(
		expenseColumns+" WHERE e.id = ? AND e.user_id = ?",
		id, userID,
	)

	e, err := scanExpense(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Expense{}, ErrExpenseNotFound
		}
		return models.Expense{}, err
	}

	return e, nil
}

func (r *ExpenseRepository) Update(e models.Expense) error {
	result, err := r.db.Exec(
		"UPDATE expenses SET amount = ?, description = ?, date = ?, category_id = ? WHERE id = ? AND user_id = ?",
		e.Amount, e.Description, e.Date.Format(models.DateLayout), e.CategoryID, e.ID, e.UserID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return ErrExpenseNotFound
	}
	return nil
}

func (r *ExpenseRepository) Delete(id int, userID int) error {
	result, err := r.db.Exec("DELETE FROM expenses WHERE id = ? AND user_id = ?", id, userID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return ErrExpenseNotFound
	}
	return nil
}

func (r *ExpenseRepository) GetAllCategories() ([]models.Category, error) {
	rows, err := r.db.Query("SELECT id, name FROM categories ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, rows.Err()
}

func (r *ExpenseRepository) GetAllFiltered(categoryID int, dateFrom, dateTo string, userID int) ([]models.Expense, error) {
	query := expenseColumns

	conditions := []string{"e.user_id = ?"}
	args := []any{userID}

	if categoryID > 0 {
		conditions = append(conditions, "e.category_id = ?")
		args = append(args, categoryID)
	}
	if dateFrom != "" {
		conditions = append(conditions, "e.date >= ?")
		args = append(args, dateFrom)
	}
	if dateTo != "" {
		conditions = append(conditions, "e.date <= ?")
		args = append(args, dateTo)
	}

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	query += " ORDER BY e.date DESC, e.id DESC"

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanExpenses(rows)
}

func (r *ExpenseRepository) GetStatsByCategory(userID int, dateFrom, dateTo string) ([]models.CategoryStat, error) {
	query := `
		SELECT COALESCE(c.name, '') AS name, SUM(e.amount) AS total
		FROM expenses e
		LEFT JOIN categories c ON e.category_id = c.id
		WHERE e.user_id = ?
	`
	var args []any
	args = append(args, userID)

	if dateFrom != "" {
		query += " AND e.date >= ?"
		args = append(args, dateFrom)
	}
	if dateTo != "" {
		query += " AND e.date <= ?"
		args = append(args, dateTo)
	}

	query += " GROUP BY COALESCE(c.name, '') ORDER BY total DESC"

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stats := make([]models.CategoryStat, 0)
	for rows.Next() {
		var s models.CategoryStat
		if err := rows.Scan(&s.Name, &s.Total); err != nil {
			return nil, err
		}
		stats = append(stats, s)
	}
	return stats, rows.Err()
}

func (r *ExpenseRepository) GetStatsByMonth(userID int, dateFrom, dateTo string) ([]models.MonthStat, error) {
	query := `
		SELECT substr(date, 1, 7) AS month, SUM(amount) AS total
		FROM expenses
		WHERE user_id = ?
	`
	var args []any
	args = append(args, userID)

	if dateFrom != "" {
		query += " AND date >= ?"
		args = append(args, dateFrom)
	}
	if dateTo != "" {
		query += " AND date <= ?"
		args = append(args, dateTo)
	}

	query += " GROUP BY 1 ORDER BY 1 ASC"

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stats := make([]models.MonthStat, 0)
	for rows.Next() {
		var s models.MonthStat
		if err := rows.Scan(&s.Month, &s.Total); err != nil {
			return nil, err
		}
		stats = append(stats, s)
	}
	return stats, rows.Err()
}
