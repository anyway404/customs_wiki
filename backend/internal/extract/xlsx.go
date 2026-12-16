package extract

import (
	"strings"

	"github.com/xuri/excelize/v2"
)

// xlsxText concatenates every non-empty cell across every sheet. Row/column
// structure isn't preserved; it's not needed for full-text search.
func xlsxText(path string) (string, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var sb strings.Builder
	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet)
		if err != nil {
			continue
		}
		for _, row := range rows {
			for _, cell := range row {
				if cell == "" {
					continue
				}
				sb.WriteString(cell)
				sb.WriteByte(' ')
			}
		}
	}
	return sb.String(), nil
}
