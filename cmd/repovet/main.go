// Command repovet runs the analyzers an editor's gopls reports by default
// that golangci-lint cannot run, so that CI fails where the editor warns. It
// is a vet tool, run through the go command with its path from
// `go tool -n repovet`. A Go repo's Taskfile does it in check:vet:
//
//	check:vet:
//	  vars:
//	    REPOVET:
//	      sh: go tool -n repovet
//	  cmds:
//	    - go vet -vettool="{{.REPOVET}}" ./...
package main

import (
	"golang.org/x/tools/go/analysis/unitchecker"

	"github.com/discobox-ai/repostd/internal/vettool"
)

func main() {
	unitchecker.Main(vettool.Analyzers()...)
}
