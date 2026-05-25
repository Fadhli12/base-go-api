package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
)

// ExportMetadata contains metadata included at the top of GDPR export files.
type ExportMetadata struct {
	UserID        string `json:"user_id"`
	CreatedAt     string `json:"created_at"`
	FormatVersion string `json:"format_version"`
}

// GDPRExportData holds the structured JSON data for a GDPR export.
// Unlike the existing NDJSON encoder, this produces a single structured JSON file
// organized by resource type: {"users": [...], "invoices": [...], ...}.
type GDPRExportData struct {
	ExportMetadata ExportMetadata     `json:"export_metadata"`
	Records        map[string][]any  `json:"-"`
}

// GDPRJSONEncoder produces a single structured JSON file for GDPR data exports.
// Format: {"export_metadata": {...}, "users": [...], "invoices": [...], ...}
// This is separate from the existing NDJSON encoder (JSONEncoder) which produces
// newline-delimited JSON for data portability import/export roundtrip.
type GDPRJSONEncoder struct {
	maxFileSize int64 // Maximum export file size in bytes (100MB default)
}

// NewGDPRJSONEncoder creates a new GDPR JSON encoder with the specified max file size.
func NewGDPRJSONEncoder(maxFileSize int64) *GDPRJSONEncoder {
	return &GDPRJSONEncoder{
		maxFileSize: maxFileSize,
	}
}

// ContentType returns the MIME type for GDPR exports.
func (e *GDPRJSONEncoder) ContentType() string {
	return "application/json"
}

// FileExtension returns the file extension for GDPR exports.
func (e *GDPRJSONEncoder) FileExtension() string {
	return "json"
}

// Encode writes a GDPR export as a single structured JSON file.
// The output format is: {"export_metadata": {...}, "users": [...], "invoices": [...], ...}
// Returns ErrFileSizeExceeded if the total size exceeds maxFileSize.
func (e *GDPRJSONEncoder) Encode(ctx context.Context, data *GDPRExportData, w io.Writer) error {
	// Create the output structure
	output := make(map[string]any)
	output["export_metadata"] = data.ExportMetadata

	// Merge all entity type arrays into the output
	for entityType, records := range data.Records {
		output[entityType] = records
	}

	// Marshal to JSON first to check size
	jsonBytes, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal GDPR export: %w", err)
	}

	// Check file size limit
	if e.maxFileSize > 0 && int64(len(jsonBytes)) > e.maxFileSize {
		return fmt.Errorf("GDPR export file size %d bytes exceeds maximum %d bytes",
			len(jsonBytes), e.maxFileSize)
	}

	// Write to output
	if _, err := w.Write(jsonBytes); err != nil {
		return fmt.Errorf("write GDPR export: %w", err)
	}

	return nil
}

// NewGDPRExportData creates a new GDPRExportData with the given user ID and metadata.
func NewGDPRExportData(userID uuid.UUID) *GDPRExportData {
	return &GDPRExportData{
		ExportMetadata: ExportMetadata{
			UserID:        userID.String(),
			CreatedAt:     time.Now().UTC().Format(time.RFC3339),
			FormatVersion: "1.0",
		},
		Records: make(map[string][]any),
	}
}

// AddRecords adds records for a specific entity type to the export data.
func (d *GDPRExportData) AddRecords(entityType string, records []any) {
	if d.Records == nil {
		d.Records = make(map[string][]any)
	}
	d.Records[entityType] = records
}

// LimitWriter wraps an io.Writer and tracks the number of bytes written.
// Returns ErrFileSizeExceeded when the limit is exceeded.
type LimitWriter struct {
	w         io.Writer
	written   int64
	limit     int64
	exceeded  bool
}

// ErrFileSizeExceeded is returned when the export file size exceeds the configured maximum.
var ErrFileSizeExceeded = fmt.Errorf("export file size exceeds maximum limit")

// NewLimitWriter creates a new LimitWriter that wraps w and limits total bytes written.
func NewLimitWriter(w io.Writer, limit int64) *LimitWriter {
	return &LimitWriter{
		w:     w,
		limit: limit,
	}
}

// Write implements io.Writer. It returns ErrFileSizeExceeded when the limit is exceeded.
func (lw *LimitWriter) Write(p []byte) (int, error) {
	if lw.exceeded {
		return 0, ErrFileSizeExceeded
	}

	if lw.limit > 0 && lw.written+int64(len(p)) > lw.limit {
		lw.exceeded = true
		return 0, ErrFileSizeExceeded
	}

	n, err := lw.w.Write(p)
	lw.written += int64(n)
	return n, err
}

// BytesWritten returns the total number of bytes written so far.
func (lw *LimitWriter) BytesWritten() int64 {
	return lw.written
}

// IsExceeded returns whether the size limit has been exceeded.
func (lw *LimitWriter) IsExceeded() bool {
	return lw.exceeded
}