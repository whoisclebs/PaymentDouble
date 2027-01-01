package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"github.com/whoisclebs/PaymentDouble/internal/provider"
)

func TestPdgenCreatesValidGoAndGSM(t *testing.T) {
	outDir := t.TempDir()
	if err := run("pagarme", "v5", outDir); err != nil {
		t.Fatalf("run: %v", err)
	}

	pkgDir := filepath.Join(outDir, "pagarme")
	fset := token.NewFileSet()
	for _, fname := range []string{"models.go", "codec.go", "provider.go"} {
		path := filepath.Join(pkgDir, fname)
		if _, err := parser.ParseFile(fset, path, nil, parser.AllErrors); err != nil {
			t.Fatalf("generated %s failed to parse: %v", fname, err)
		}
	}

	yamlBytes, err := os.ReadFile(filepath.Join(pkgDir, "errors.yaml"))
	if err != nil {
		t.Fatalf("read errors.yaml: %v", err)
	}
	tbl, err := provider.LoadGSM(yamlBytes)
	if err != nil {
		t.Fatalf("generated errors.yaml failed to load: %v", err)
	}
	if tbl.Provider != "pagarme" || tbl.APIVersion != "v5" {
		t.Fatalf("unexpected GSM metadata: %+v", tbl)
	}
}
