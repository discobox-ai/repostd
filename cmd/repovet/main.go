// Command repovet runs the analyzers an editor's gopls reports by default
// that golangci-lint cannot run, so that CI fails where the editor warns. It
// is a vet tool, built to a known path and run through the go command. A Go
// repo's Taskfile does it in check:vet:
//
//	build:vet-tool:
//	  cmds:
//	    - go build -o build/tools/{{.VET_BIN}} github.com/discobox-ai/repostd/cmd/repovet
//
//	check:vet:
//	  deps: [build:vet-tool]
//	  cmds:
//	    - go vet -vettool=build/tools/{{.VET_BIN}} ./...
package main

import (
	"golang.org/x/tools/go/analysis/unitchecker"

	"github.com/discobox-ai/repostd/internal/vettool"
)

func main() {
	unitchecker.Main(vettool.Analyzers()...)
}
