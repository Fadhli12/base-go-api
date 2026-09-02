package request

// SubmitBulkRequest is the HTTP DTO for submitting a bulk operation.
// It allows parsing the dynamic payload JSON array into a slice of interface{}.
type SubmitBulkRequest struct {
	Action  string      `json:"action" validate:"required"`
	Payload interface{} `json:"payload" validate:"required"` // expected to be []interface{}
}
