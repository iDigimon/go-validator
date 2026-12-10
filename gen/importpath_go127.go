//go:build go1.27

package gen

import "strings"

func importPathBase(importPath string) string {
	if _, base, ok := strings.CutLast(importPath, "/"); ok {
		return base
	}
	return importPath
}
