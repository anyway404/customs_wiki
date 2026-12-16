package extract

import (
	"errors"
	"path/filepath"
	"strings"
)

// ErrUnsupported is returned for file extensions that are not (yet) indexed
// for full-text search. Callers must skip and log these rather than treat
// them as a fatal indexing error.
var ErrUnsupported = errors.New("dateiformat wird fuer die volltextsuche nicht unterstuetzt")

// Text extracts the plain-text content of the file at path for full-text
// indexing, based on its file extension.
func Text(path string) (string, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf":
		return pdfText(path)
	case ".docx":
		return docxText(path)
	case ".xlsx":
		return xlsxText(path)
	case ".eml":
		return emlText(path)
	case ".txt":
		return txtText(path)
	default:
		return "", ErrUnsupported
	}
}
