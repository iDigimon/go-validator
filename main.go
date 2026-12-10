//go:build ignore

// Run with go run main.go --in model.go.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/iDigimon/go-validator/gen"
)

func main() {
	in := flag.String("in", "", "Go source file containing the model structs (required)")
	out := flag.String("out", "", "output Go file (default: <in>_validate.gen.go, use the input path with --overwrite to update in place)")
	overwrite := flag.Bool("overwrite", false, "update methods in an existing output file")
	pkg := flag.String("package", "", "expected Go package name (default: inferred from input)")
	flag.Parse()
	if *in == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *out == "" {
		*out = strings.TrimSuffix(*in, ".go") + "_validate.gen.go"
	}
	if err := gen.WriteSourceFile(*in, *out, *pkg, *overwrite); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
