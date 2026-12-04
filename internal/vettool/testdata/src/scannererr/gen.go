// Code generated for a test. DO NOT EDIT.

package scannererr

import (
	"bufio"
	"io"
)

func genLines(r io.Reader) int {
	s := bufio.NewScanner(r)
	n := 0
	for s.Scan() {
		n++
	}
	return n
}
