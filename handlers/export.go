package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"project/models"
)

func (h *Handler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	userID := h.getUserID(r)
	categoryID, dateFrom, dateTo, filterError := parseFilter(r)
	if filterError != "" {
		h.renderBadRequest(w, r, filterError)
		return
	}

	expenses, err := h.db.GetAllFiltered(categoryID, dateFrom, dateTo, userID)
	if err != nil {
		h.renderServerError(w, r, err)
		return
	}

	filename := "expenses-" + time.Now().Format(models.DateLayout) + ".csv"

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)

	fmt.Fprint(w, "\uFEFF")

	writer := csv.NewWriter(w)
	defer writer.Flush()

	err = writer.Write([]string{"дата", "категория", "описание", "сумма"})
	if err != nil {
		fmt.Printf("экспорт csv: %s\n", err)
		return
	}

	for _, e := range expenses {
		record := []string{
			e.Date.Format(models.DateLayout),
			e.CategoryName,
			e.Description,
			strconv.Itoa(e.Amount),
		}

		err = writer.Write(record)
		if err != nil {
			fmt.Printf("экспорт csv: %s\n", err)
			return
		}
	}

	err = writer.Error()
	if err != nil {
		fmt.Printf("экспорт csv: %s\n", err)
	}
}
