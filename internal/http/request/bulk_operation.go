package request

import "github.com/go-playground/validator/v10"

var bulkValidate = validator.New()

// SubmitBulkRequest is the HTTP DTO for submitting a bulk operation.
// It allows parsing the dynamic payload JSON array into a slice of interface{}.
type SubmitBulkRequest struct {
	Action  string      `json:"action" validate:"required"`
	Payload interface{} `json:"payload" validate:"required"` // expected to be []interface{}
}

// Validate validates the request struct.
func (r *SubmitBulkRequest) Validate() error {
	return bulkValidate.Struct(r)
}
