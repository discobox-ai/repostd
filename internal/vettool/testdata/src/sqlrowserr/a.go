package sqlrowserr

import "database/sql"

func names(db *sql.DB) []string {
	rows, err := db.Query("SELECT name FROM t") // want `rows.Err`
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}
