package schema

import (
	"reflect"
	"testing"

	"github.com/iDigimon/go-validator"
)

func TestUserValidationTags(t *testing.T) {
	user := reflect.TypeFor[User]()
	for i := range user.NumField() {
		field := user.Field(i)
		if _, err := validator.Parse(field.Tag.Get("validate")); err != nil {
			t.Errorf("%s: %v", field.Name, err)
		}
	}
}

func TestUserValidateRange(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   int64
		want bool
	}{{"aa", 1, true}, {"bb", 64, true}, {"a", 1, false}, {"bb", 65, false}} {
		age := int64(18)
		user := User{Username: tc.name, UserID: tc.id, Age: &age, Avatar: "avatar"}
		var v validator.Validator = &user
		if err := v.Validate(); (err == nil) != tc.want {
			t.Errorf("username %q, user ID %d: got %v, want valid=%t", tc.name, tc.id, err, tc.want)
		}
	}
}
