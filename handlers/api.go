package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
)

func respondJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	err := json.NewEncoder(w).Encode(data)
	if err != nil {
		fmt.Printf("ответ json: %s\n", err)
	}
}

func (h *Handler) APIStatsByCategory(w http.ResponseWriter, r *http.Request) {
	userID := h.getUserID(r)

	_, dateFrom, dateTo, filterError := parseFilter(r)
	if filterError != "" {
		http.Error(w, filterError, http.StatusBadRequest)
		return
	}

	stats, err := h.db.GetStatsByCategory(userID, dateFrom, dateTo)
	if err != nil {
		http.Error(w, "Ошибка базы данных", http.StatusInternalServerError)
		return
	}

	respondJSON(w, http.StatusOK, stats)
}

func (h *Handler) APIStatsByMonth(w http.ResponseWriter, r *http.Request) {
	userID := h.getUserID(r)

	_, dateFrom, dateTo, filterError := parseFilter(r)
	if filterError != "" {
		http.Error(w, filterError, http.StatusBadRequest)
		return
	}

	stats, err := h.db.GetStatsByMonth(userID, dateFrom, dateTo)
	if err != nil {
		http.Error(w, "Ошибка базы данных", http.StatusInternalServerError)
		return
	}

	respondJSON(w, http.StatusOK, stats)
}
