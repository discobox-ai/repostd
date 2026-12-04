package fmtappendf

import "fmt"

func label(n int) []byte {
	return []byte(fmt.Sprintf("n=%d", n)) // want `Replace \[\]byte\(fmt.Sprintf...\) with fmt.Appendf`
}
