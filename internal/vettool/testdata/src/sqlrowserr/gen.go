// Code generated for a test. DO NOT EDIT.

package sqlrowserr

import "database/sql"

func genNames(db *sql.DB) int {
	rows, err := db.Query("SELECT name FROM t")
	if err != nil {
		return 0
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	return n
}
