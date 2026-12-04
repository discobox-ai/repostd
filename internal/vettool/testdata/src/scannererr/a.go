package scannererr

import (
	"bufio"
	"io"
)

func lines(r io.Reader) int {
	s := bufio.NewScanner(r) // want `without final check of s.Err\(\)`
	n := 0
	for s.Scan() {
		n++
	}
	return n
}
