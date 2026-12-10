//go:build !go1.27

package gen

import "path"

func importPathBase(importPath string) string {
	return path.Base(importPath)
}
