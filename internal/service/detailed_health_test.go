package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/logger"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func testCfg() config.DetailedHealthConfig {
	c := config.DefaultDetailedHealthConfig()
	c.OverallTimeout = 1 * time.Second
	c.ComponentTimeout = 500 * time.Millisecond
	return c
}

func TestDetailedHealthService_CheckDB_NilDB(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	r := svc.checkDB(context.Background())
	assert.Equal(t, StatusNotConfigured, r.Status)
	assert.Equal(t, "database", r.Name)
}

func TestDetailedHealthService_CheckCache_NilRedis(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	r := svc.checkCache(context.Background())
	assert.Equal(t, StatusNotConfigured, r.Status)
	assert.Equal(t, "cache", r.Name)
}

func TestDetailedHealthService_CheckStorage_NilStorage(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	r := svc.checkStorage(context.Background())
	assert.Equal(t, StatusNotConfigured, r.Status)
	assert.Equal(t, "storage", r.Name)
}

func TestDetailedHealthService_CheckEmail_NilProvider(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	r := svc.checkEmail(context.Background())
	assert.Equal(t, StatusNotConfigured, r.Status)
	assert.Equal(t, "email", r.Name)
}

func TestDetailedHealthService_CheckEmail_ErrNotConfigured(t *testing.T) {
	provider := &mockEmailProvider{healthErr: ErrNotConfigured}
	svc := NewDetailedHealthService(nil, nil, nil, provider, nil, testCfg(), logger.NewMockLogger())
	r := svc.checkEmail(context.Background())
	assert.Equal(t, StatusNotConfigured, r.Status)
}

func TestDetailedHealthService_CheckEmail_Unhealthy(t *testing.T) {
	provider := &mockEmailProvider{healthErr: errors.New("connection refused to smtp.example.com:587")}
	svc := NewDetailedHealthService(nil, nil, nil, provider, nil, testCfg(), logger.NewMockLogger())
	r := svc.checkEmail(context.Background())
	assert.Equal(t, StatusUnhealthy, r.Status)
	assert.Equal(t, "connection refused", r.Error)
}

func TestDetailedHealthService_CheckEmail_Ok(t *testing.T) {
	provider := &mockEmailProvider{healthErr: nil}
	cfg := testCfg()
	cfg.EmailDegradedThreshold = 10 * time.Second
	svc := NewDetailedHealthService(nil, nil, nil, provider, nil, cfg, logger.NewMockLogger())
	r := svc.checkEmail(context.Background())
	assert.Equal(t, StatusOk, r.Status)
	assert.GreaterOrEqual(t, r.LatencyMs, int64(0))
}

func TestDetailedHealthService_CheckWorkers_NoWorkers(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	r := svc.checkWorkers(context.Background())
	assert.Equal(t, StatusUnknown, r.Status)
	assert.Equal(t, "workers", r.Name)
}

func TestDetailedHealthService_CheckWorkers_AllAlive(t *testing.T) {
	now := time.Now()
	w := &mockWorkerHealth{alive: true, lastProcessed: now}
	svc := NewDetailedHealthService(nil, nil, nil, nil, []WorkerHealth{w}, testCfg(), logger.NewMockLogger())
	r := svc.checkWorkers(context.Background())
	assert.Equal(t, StatusOk, r.Status)
}

func TestDetailedHealthService_CheckWorkers_Dead(t *testing.T) {
	w := &mockWorkerHealth{alive: false}
	svc := NewDetailedHealthService(nil, nil, nil, nil, []WorkerHealth{w}, testCfg(), logger.NewMockLogger())
	r := svc.checkWorkers(context.Background())
	assert.Equal(t, StatusUnhealthy, r.Status)
}

func TestDetailedHealthService_CheckWorkers_Stale(t *testing.T) {
	stale := time.Now().Add(-2 * time.Minute)
	w := &mockWorkerHealth{alive: true, lastProcessed: stale}
	svc := NewDetailedHealthService(nil, nil, nil, nil, []WorkerHealth{w}, testCfg(), logger.NewMockLogger())
	r := svc.checkWorkers(context.Background())
	assert.Equal(t, StatusDegraded, r.Status)
}

func TestDetailedHealthService_CheckWorkers_QueueDepthMetadata(t *testing.T) {
	now := time.Now()
	w := &mockWorkerHealth{alive: true, lastProcessed: now, queueDepth: 42}
	svc := NewDetailedHealthService(nil, nil, nil, nil, []WorkerHealth{w}, testCfg(), logger.NewMockLogger())
	r := svc.checkWorkers(context.Background())
	require.NotNil(t, r.Metadata)
	details, ok := r.Metadata["mock_worker"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, int64(42), details["queue_depth"])
}

func TestDetailedHealthService_CheckWorkers_QueueDepthNotSupported(t *testing.T) {
	now := time.Now()
	w := &mockWorkerHealth{alive: true, lastProcessed: now, queueErr: ErrNotSupported}
	svc := NewDetailedHealthService(nil, nil, nil, nil, []WorkerHealth{w}, testCfg(), logger.NewMockLogger())
	r := svc.checkWorkers(context.Background())
	require.NotNil(t, r.Metadata)
	details, ok := r.Metadata["mock_worker"].(map[string]any)
	require.True(t, ok)
	assert.Nil(t, details["queue_depth"])
}

func TestDetailedHealthService_Aggregate_AllOk(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	results := map[string]ComponentCheckResult{
		"database": {Status: StatusOk},
		"cache":    {Status: StatusOk},
	}
	assert.Equal(t, StatusOk, svc.aggregate(results))
}

func TestDetailedHealthService_Aggregate_OneDegraded(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	results := map[string]ComponentCheckResult{
		"database": {Status: StatusOk},
		"cache":    {Status: StatusDegraded},
	}
	assert.Equal(t, StatusDegraded, svc.aggregate(results))
}

func TestDetailedHealthService_Aggregate_OneUnhealthy(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	results := map[string]ComponentCheckResult{
		"database": {Status: StatusUnhealthy},
		"cache":    {Status: StatusDegraded},
	}
	assert.Equal(t, StatusUnhealthy, svc.aggregate(results))
}

func TestDetailedHealthService_Aggregate_NotConfiguredIsOk(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	results := map[string]ComponentCheckResult{
		"database": {Status: StatusOk},
		"email":    {Status: StatusNotConfigured},
	}
	assert.Equal(t, StatusOk, svc.aggregate(results))
}

func TestDetailedHealthService_Aggregate_UnknownIsDegraded(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	results := map[string]ComponentCheckResult{
		"database": {Status: StatusOk},
		"workers":  {Status: StatusUnknown},
	}
	assert.Equal(t, StatusDegraded, svc.aggregate(results))
}

func TestSanitizeErrorMessage_Nil(t *testing.T) {
	assert.Equal(t, "", sanitizeErrorMessage(nil))
}

func TestSanitizeErrorMessage_DeadlineExceeded(t *testing.T) {
	assert.Equal(t, "timeout", sanitizeErrorMessage(context.DeadlineExceeded))
}

func TestSanitizeErrorMessage_Canceled(t *testing.T) {
	assert.Equal(t, "cancelled", sanitizeErrorMessage(context.Canceled))
}

func TestSanitizeErrorMessage_ConnectionRefused(t *testing.T) {
	err := errors.New("dial tcp: connection refused to postgres://admin:hunter2@10.0.0.1:5432/db")
	result := sanitizeErrorMessage(err)
	assert.Equal(t, "connection refused", result)
	assert.NotContains(t, result, "admin")
	assert.NotContains(t, result, "hunter2")
	assert.NotContains(t, result, "10.0.0.1")
	assert.NotContains(t, result, "5432")
	assert.NotContains(t, result, "postgres://")
}

func TestSanitizeErrorMessage_NoSuchHost(t *testing.T) {
	err := errors.New("dial tcp: lookup smtp.example.com: no such host")
	assert.Equal(t, "unreachable", sanitizeErrorMessage(err))
}

func TestSanitizeErrorMessage_AuthFailed(t *testing.T) {
	err := errors.New("535 Authentication failed: bad username / password")
	assert.Equal(t, "authentication failed", sanitizeErrorMessage(err))
}

func TestSanitizeErrorMessage_TLS(t *testing.T) {
	err := errors.New("tls: x509: certificate signed by unknown authority")
	assert.Equal(t, "tls error", sanitizeErrorMessage(err))
}

func TestSanitizeErrorMessage_PermissionDenied(t *testing.T) {
	err := errors.New("permission denied for relation users")
	assert.Equal(t, "permission denied", sanitizeErrorMessage(err))
}

func TestSanitizeErrorMessage_Default(t *testing.T) {
	err := errors.New("something completely different")
	assert.Equal(t, "internal error", sanitizeErrorMessage(err))
}

func TestDetailedHealthService_RunCheckSafe_Panic(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	panicCheck := func(ctx context.Context) ComponentCheckResult {
		panic("boom")
	}
	r := svc.runCheckSafe(context.Background(), "test", panicCheck)
	assert.Equal(t, StatusUnhealthy, r.Status)
	assert.Equal(t, "internal check error", r.Error)
	assert.Equal(t, "test", r.Name)
}

func TestDetailedHealthService_RunCheckSafe_Normal(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	normalCheck := func(ctx context.Context) ComponentCheckResult {
		return ComponentCheckResult{Name: "test", Status: StatusOk, LatencyMs: 5}
	}
	r := svc.runCheckSafe(context.Background(), "test", normalCheck)
	assert.Equal(t, StatusOk, r.Status)
	assert.Equal(t, "test", r.Name)
}

func TestDetailedHealthService_Check_NoComponents(t *testing.T) {
	svc := NewDetailedHealthService(nil, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	report, err := svc.Check(context.Background())
	require.NoError(t, err)
	assert.NotNil(t, report)
	assert.Equal(t, StatusDegraded, report.Status)
	assert.NotEmpty(t, report.Timestamp)
	assert.Len(t, report.Components, 5)

	assert.Equal(t, StatusNotConfigured, report.Components["database"].Status)
	assert.Equal(t, StatusNotConfigured, report.Components["cache"].Status)
	assert.Equal(t, StatusNotConfigured, report.Components["storage"].Status)
	assert.Equal(t, StatusNotConfigured, report.Components["email"].Status)
	assert.Equal(t, StatusUnknown, report.Components["workers"].Status)
}

func TestDetailedHealthService_Check_WithDB(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping DB test in short mode")
	}
	db, err := gorm.Open(postgres.Open("postgres://localhost:5432/test?sslmode=disable"), &gorm.Config{})
	if err != nil {
		t.Skip("no postgres available")
	}
	svc := NewDetailedHealthService(db, nil, nil, nil, nil, testCfg(), logger.NewMockLogger())
	report, err := svc.Check(context.Background())
	require.NoError(t, err)
	assert.NotNil(t, report)
	dbResult, ok := report.Components["database"]
	assert.True(t, ok)
	assert.NotEqual(t, StatusNotConfigured, dbResult.Status)
}

type mockEmailProvider struct {
	healthErr error
}

func (m *mockEmailProvider) Send(ctx context.Context, email *EmailMessage) (string, error) {
	return "", nil
}
func (m *mockEmailProvider) Name() string {
	return "mock"
}
func (m *mockEmailProvider) HealthCheck(ctx context.Context) error {
	return m.healthErr
}

type mockWorkerHealth struct {
	alive         bool
	lastProcessed time.Time
	queueDepth    int64
	queueErr      error
}

func (m *mockWorkerHealth) Name() string {
	return "mock_worker"
}
func (m *mockWorkerHealth) IsAlive() bool {
	return m.alive
}
func (m *mockWorkerHealth) LastProcessedAt() time.Time {
	return m.lastProcessed
}
func (m *mockWorkerHealth) QueueDepth() (int64, error) {
	if m.queueErr != nil {
		return 0, m.queueErr
	}
	return m.queueDepth, nil
}

var _ EmailProvider = (*mockEmailProvider)(nil)
var _ WorkerHealth = (*mockWorkerHealth)(nil)
var _ *redis.Client = (*redis.Client)(nil)
