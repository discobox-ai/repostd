package vettool_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/discobox-ai/repostd/internal/vettool"
)

// Each analyzer reports what gopls flags, except in a generated file.
func TestAnalyzersReportWhatGoplsFlagsOutsideGeneratedFiles(t *testing.T) {
	for _, a := range vettool.Analyzers() {
		t.Run(a.Name, func(t *testing.T) {
			analysistest.Run(t, analysistest.TestData(), a, a.Name)
		})
	}
}
