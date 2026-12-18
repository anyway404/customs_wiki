package main

import (
	"database/sql"
	"net/http"

	"customswiki/internal/customers"
)

// handleCustomers serves the customer list (GET) and customer creation
// (POST) on the same collection route.
func handleCustomers(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			list, err := customers.List(database)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if list == nil {
				list = []customers.Customer{}
			}
			writeJSON(w, http.StatusOK, map[string]any{"customers": list})

		case http.MethodPost:
			var body customers.Input
			if !decodeJSON(w, r, &body) {
				return
			}
			created, err := customers.Create(database, documentsRoot, body)
			if err != nil {
				status := http.StatusInternalServerError
				if err == customers.ErrNameRequired || err == customers.ErrNameTaken {
					status = http.StatusBadRequest
				}
				writeJSONError(w, status, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, created)

		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	}
}

func handleCustomerByID(database *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "Ungueltige Kunden-ID")
		if !ok {
			return
		}

		switch r.Method {
		case http.MethodGet:
			customer, err := customers.Get(database, id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if customer == nil {
				writeJSONError(w, http.StatusNotFound, "Kunde nicht gefunden")
				return
			}
			writeJSON(w, http.StatusOK, customer)

		case http.MethodPut:
			var body customers.Input
			if !decodeJSON(w, r, &body) {
				return
			}
			updated, err := customers.Update(database, id, body)
			if err != nil {
				status := http.StatusInternalServerError
				switch err {
				case customers.ErrNameRequired, customers.ErrNameTaken:
					status = http.StatusBadRequest
				case customers.ErrNotFound:
					status = http.StatusNotFound
				}
				writeJSONError(w, status, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, updated)

		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	}
}
