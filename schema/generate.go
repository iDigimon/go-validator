//go:build ignore

package main

import (
	"log"
	"reflect"

	"github.com/iDigimon/go-validator/gen"
	"github.com/iDigimon/go-validator/schema"
)

func main() {
	if err := gen.WriteFile("user_validate.gen.go", reflect.TypeFor[schema.User]()); err != nil {
		log.Fatal(err)
	}
}
