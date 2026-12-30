package dashboard

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type UsersTablePayload struct {
	Columns []string
	Rows    [][]string
}

func GetDatabaseButtons() []ToolButton {
	return []ToolButton{
		{Href: "/dashboard/users", Label: "Tabella Utenti"},
	}
}

func FetchAllUsers(db *sql.DB) (UsersTablePayload, error) {
	var result UsersTablePayload
	if db == nil {
		return result, errors.New("connessione al database non inizializzata")
	}

	rows, err := db.Query("SELECT * FROM users ORDER BY id ASC")
	if err != nil {
		return result, err
	}
	defer rows.Close()

	allCols, err := rows.Columns()
	if err != nil {
		return result, err
	}

	var visibleIndexes []int
	for i, col := range allCols {
		lower := strings.ToLower(col)
		if strings.Contains(lower, "password") || strings.Contains(lower, "hash") {
			continue
		}
		visibleIndexes = append(visibleIndexes, i)
		result.Columns = append(result.Columns, col)
	}

	for rows.Next() {
		rawVals := make([]any, len(allCols))
		valPtrs := make([]any, len(allCols))
		for i := range rawVals {
			valPtrs[i] = &rawVals[i]
		}

		if err := rows.Scan(valPtrs...); err != nil {
			return result, err
		}

		var rowStrings []string
		for _, idx := range visibleIndexes {
			rowStrings = append(rowStrings, formatDBValue(rawVals[idx]))
		}
		result.Rows = append(result.Rows, rowStrings)
	}

	return result, rows.Err()
}

func formatDBValue(v any) string {
	if v == nil {
		return "NULL"
	}
	switch val := v.(type) {
	case []byte:
		return string(val)
	case time.Time:
		return val.Format("02/01/2006 15:04:05")
	default:
		return fmt.Sprintf("%v", val)
	}
}
