package customers

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Customer is a customer profile row, ready for JSON encoding.
type Customer struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	FolderName    string `json:"folderName"`
	Number        string `json:"number"`
	Address       string `json:"address"`
	City          string `json:"city"`
	Contact       string `json:"contact"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	Notes         string `json:"notes"`
	DocumentCount int    `json:"documentCount"`
	CreatedAt     string `json:"createdAt"`
}

// Input is the user-editable fields for creating or updating a customer.
type Input struct {
	Name    string
	Number  string
	Address string
	City    string
	Contact string
	Email   string
	Phone   string
	Notes   string
}

var (
	ErrNameRequired = errors.New("Name ist erforderlich")
	ErrNotFound     = errors.New("Kunde nicht gefunden")
	ErrNameTaken    = errors.New("Ein Kunde mit diesem Namen existiert bereits")
)

var invalidFolderChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// sanitizeFolderName turns a customer name into a safe Windows folder name:
// strips characters Windows forbids in file/folder names, collapses
// whitespace, and trims the trailing dots/spaces Windows silently strips
// (leaving them in would make the folder we create not match the name we
// think it has).
func sanitizeFolderName(name string) string {
	cleaned := invalidFolderChars.ReplaceAllString(name, "")
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	cleaned = strings.TrimRight(cleaned, " .")
	if cleaned == "" {
		cleaned = "Kunde"
	}
	return cleaned
}

// Create inserts a new customer and ensures a matching document folder
// exists under root, so the existing folder-per-customer scanner/upload
// model (see internal/documents, internal/index) picks it up automatically.
func Create(db *sql.DB, root string, input Input) (Customer, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return Customer{}, ErrNameRequired
	}

	folderName, err := uniqueFolderName(db, root, name)
	if err != nil {
		return Customer{}, err
	}

	if err := os.MkdirAll(filepath.Join(root, folderName), 0o755); err != nil {
		return Customer{}, fmt.Errorf("Kundenordner konnte nicht erstellt werden: %w", err)
	}

	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := db.Exec(
		`INSERT INTO customers (name, folder_name, number, address, city, contact, email, phone, notes, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		name, folderName, input.Number, input.Address, input.City, input.Contact, input.Email, input.Phone, input.Notes,
		createdAt,
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return Customer{}, ErrNameTaken
		}
		return Customer{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Customer{}, err
	}

	return Customer{
		ID:         id,
		Name:       name,
		FolderName: folderName,
		Number:     input.Number,
		Address:    input.Address,
		City:       input.City,
		Contact:    input.Contact,
		Email:      input.Email,
		Phone:      input.Phone,
		Notes:      input.Notes,
		CreatedAt:  createdAt,
	}, nil
}

// Update edits a customer's profile fields. The folder_name (and therefore
// the physical document folder and every existing document's `customer`
// link) is deliberately never changed here — it's a stable internal key
// created once at Create time, while Name is just the editable display
// name shown in the UI. Renaming a customer must not silently disconnect
// their existing documents.
func Update(db *sql.DB, id int64, input Input) (Customer, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return Customer{}, ErrNameRequired
	}

	result, err := db.Exec(
		`UPDATE customers SET name = ?, number = ?, address = ?, city = ?, contact = ?, email = ?, phone = ?, notes = ?
		 WHERE id = ?`,
		name, input.Number, input.Address, input.City, input.Contact, input.Email, input.Phone, input.Notes, id,
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return Customer{}, ErrNameTaken
		}
		return Customer{}, err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return Customer{}, err
	}
	if rowsAffected == 0 {
		return Customer{}, ErrNotFound
	}

	updated, err := Get(db, id)
	if err != nil {
		return Customer{}, err
	}
	return *updated, nil
}

// uniqueFolderName sanitizes name into a folder name and appends " (2)",
// " (3)", ... if it collides with an existing customer's folder or an
// already-existing directory on disk (e.g. one created manually before this
// customer record existed).
func uniqueFolderName(db *sql.DB, root, name string) (string, error) {
	base := sanitizeFolderName(name)
	candidate := base
	for i := 2; ; i++ {
		var exists int
		err := db.QueryRow(`SELECT 1 FROM customers WHERE folder_name = ?`, candidate).Scan(&exists)
		if err != nil && err != sql.ErrNoRows {
			return "", err
		}
		inDB := err == nil

		_, statErr := os.Stat(filepath.Join(root, candidate))
		onDisk := statErr == nil

		if !inDB && !onDisk {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s (%d)", base, i)
	}
}

const listSelect = `
SELECT c.id, c.name, c.folder_name, c.number, c.address, c.city, c.contact, c.email, c.phone, c.notes, c.created_at,
       (SELECT COUNT(*) FROM documents d WHERE d.customer = c.folder_name AND d.missing_since IS NULL) AS document_count
FROM customers c
`

// List returns every customer, alphabetically by name, with a live
// document count joined from the documents table.
func List(db *sql.DB) ([]Customer, error) {
	rows, err := db.Query(listSelect + " ORDER BY c.name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCustomers(rows)
}

// Get returns one customer by ID, or nil if it doesn't exist.
func Get(db *sql.DB, id int64) (*Customer, error) {
	rows, err := db.Query(listSelect+" WHERE c.id = ?", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results, err := scanCustomers(rows)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}
	return &results[0], nil
}

func scanCustomers(rows *sql.Rows) ([]Customer, error) {
	var results []Customer
	for rows.Next() {
		var c Customer
		var number, address, city, contact, email, phone, notes sql.NullString
		if err := rows.Scan(
			&c.ID, &c.Name, &c.FolderName, &number, &address, &city, &contact, &email, &phone, &notes, &c.CreatedAt,
			&c.DocumentCount,
		); err != nil {
			return nil, err
		}
		c.Number = number.String
		c.Address = address.String
		c.City = city.String
		c.Contact = contact.String
		c.Email = email.String
		c.Phone = phone.String
		c.Notes = notes.String
		results = append(results, c)
	}
	return results, rows.Err()
}
