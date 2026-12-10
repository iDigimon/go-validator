//go:build !validator_generate

package schema

// Validate implements validator.Validator using the rules generated from User's tags.
func (u *User) Validate() error { return u.Valid() }
