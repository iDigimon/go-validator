package schema

//go:generate go run -tags validator_generate generate.go

type User struct {
	Username string `json:"username" validate:"Range(min='aa',max='bb')"`
	UserID   int64  `json:"user_id" validate:"Range(min=1,max=64)"`
	Sex      int8   `json:"sex" validate:"OneOf(0,1,2)"`
	Age      *int64 `json:"age" validate:"NotNil"`
	Avatar   string `json:"avatar" validate:"Length(min=1,max=10)"`
}
