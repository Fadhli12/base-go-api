package request

// DataExportRequestDTO represents a request to create a GDPR data export.
// No body fields needed — export type is implicit (GDPR structured JSON, all entity types).
// The user_id and org_id are extracted from JWT/context.
type DataExportRequestDTO struct{}

// ListDataExportsQuery represents query parameters for listing data exports.
type ListDataExportsQuery struct {
	Page     int `query:"page" validate:"min=1"`
	PageSize int `query:"page_size" validate:"min=1,max=100"`
}

// Validate validates and applies defaults to ListDataExportsQuery.
func (q *ListDataExportsQuery) Validate() error {
	if err := validate.Struct(q); err != nil {
		return err
	}
	if q.PageSize <= 0 {
		q.PageSize = 20
	}
	if q.PageSize > 100 {
		q.PageSize = 100
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	return nil
}
