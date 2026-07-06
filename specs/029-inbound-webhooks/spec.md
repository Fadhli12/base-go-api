# Feature Specification: Inbound Webhook Processing

**Feature Branch**: `029-inbound-webhooks`
**Created**: 2026-07-06
**Status**: Draft
**Input**: User description: "Inbound Webhook Processing — handle incoming events from Stripe, GitHub, Slack, etc. with signature verification, routing, and processing. Builds on existing outbound webhook system + job queue."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Receive and Verify Third-Party Webhooks (Priority: P1)

A platform operator registers an inbound webhook endpoint (e.g., `/webhooks/inbound/stripe-payments`) and configures a shared secret for signature verification. When a third-party service (Stripe, GitHub, Slack) sends an HTTP POST to that endpoint, the system verifies the signature, stores the raw payload, and queues it for asynchronous processing — all without requiring JWT authentication (the signature IS the authentication).

**Why this priority**: This is the core deliverable. Without receiving and verifying inbound webhooks, the feature has no value. Everything else builds on this.

**Independent Test**: Can be fully tested by sending a signed POST request to `/webhooks/inbound/:path` and verifying the system accepts it, stores the delivery record, and queues it for processing. An unsigned or incorrectly signed request must be rejected with 401.

**Acceptance Scenarios**:

1. **Given** an inbound webhook config exists for path `stripe-payments` with provider `stripe` and a secret, **When** Stripe sends a POST to `/webhooks/inbound/stripe-payments` with a valid `Stripe-Signature` header, **Then** the system returns 200, stores the raw payload + headers as a delivery record with status `pending`, and queues it for async processing.
2. **Given** the same config, **When** a POST arrives with an invalid or missing signature header, **Then** the system returns 401 and does NOT store or process the payload.
3. **Given** the same config, **When** a POST arrives with a valid signature but the timestamp is older than the configured tolerance window (e.g., 5 minutes), **Then** the system returns 401 (replay protection).
4. **Given** no inbound webhook config exists for path `unknown-service`, **When** a POST arrives at `/webhooks/inbound/unknown-service`, **Then** the system returns 404.
5. **Given** an inbound webhook config exists but is marked `active=false`, **When** a POST arrives at its path, **Then** the system returns 404 (inactive configs are invisible to incoming requests).

---

### User Story 2 - Asynchronous Processing with Retry (Priority: P2)

After a webhook is received and verified, the system processes it asynchronously. Processing means: parse the payload, determine the event type, publish an EventBus event so downstream services (activity feed, analytics, outbound webhooks) can react, and mark the delivery as `completed`. If processing fails, the system retries with exponential backoff up to a configurable maximum.

**Why this priority**: Receiving is useless without processing. This is the second half of the core value — turning raw payloads into actionable domain events.

**Independent Test**: Can be tested by submitting a webhook delivery, waiting for the worker to process it, and verifying the delivery status changes to `completed` and an EventBus event was published. Simulating a processing failure should trigger a retry.

**Acceptance Scenarios**:

1. **Given** a delivery with status `pending`, **When** the background worker picks it up, **Then** the delivery status transitions to `processing`, the payload is parsed, an EventBus event `inbound_webhook.received.<provider>` is published, and the status transitions to `completed` with `processed_at` set.
2. **Given** a delivery where processing fails (e.g., malformed payload), **When** the worker handles the error, **Then** the delivery status is set to `failed`, `attempts` is incremented, `error` is set, and if retries remain, `next_retry_at` is set with backoff (1min → 5min → 30min).
3. **Given** a delivery that has exhausted all retry attempts, **When** the worker attempts processing, **Then** the delivery status is set to `failed` with no `next_retry_at` (terminal state), and the error is recorded.
4. **Given** a delivery stuck in `processing` status for more than the stuck timeout (e.g., 5 minutes), **When** the stuck-delivery reaper runs, **Then** the delivery is reset to `pending` with incremented attempts for retry.

---

### User Story 3 - Admin Management of Inbound Webhook Configs (Priority: P3)

An administrator wants to create, view, update, and delete inbound webhook configurations via authenticated API endpoints. They also want to list deliveries for a config and replay failed deliveries.

**Why this priority**: Operators need to manage configs without direct DB access. This is the management plane — important but not the core ingestion flow.

**Independent Test**: Can be tested by creating a config via `POST /api/v1/inbound-webhooks`, listing deliveries via `GET /api/v1/inbound-webhooks/:id/deliveries`, and replaying a failed delivery via `POST /api/v1/inbound-webhooks/deliveries/:id/replay`.

**Acceptance Scenarios**:

1. **Given** an admin user with `inbound_webhook:manage` permission, **When** they POST to `/api/v1/inbound-webhooks` with a name, provider, and events list, **Then** a new config is created with a unique `endpoint_path` and a generated secret, and the secret is returned in the response (only visible on creation).
2. **Given** an admin user, **When** they GET `/api/v1/inbound-webhooks`, **Then** they receive a paginated list of configs with the secret field excluded.
3. **Given** an admin user, **When** they PUT `/api/v1/inbound-webhooks/:id` to change the secret, **Then** a new secret is generated and returned (old secret is invalidated).
4. **Given** an admin user, **When** they DELETE `/api/v1/inbound-webhooks/:id`, **Then** the config is soft-deleted and the endpoint path becomes available for reuse.
5. **Given** an admin user, **When** they POST `/api/v1/inbound-webhooks/deliveries/:id/replay`, **Then** a failed delivery is reset to `pending` and re-queued for processing.
6. **Given** a non-admin user without `inbound_webhook:view` permission, **When** they GET `/api/v1/inbound-webhooks`, **Then** they receive 403.

---

### User Story 4 - Delivery Retention and Cleanup (Priority: P4)

Completed and failed delivery records accumulate over time. An administrator wants old deliveries to be automatically cleaned up after a configurable retention period (default 90 days) so the database doesn't grow unbounded.

**Why this priority**: Operational hygiene. Not critical for MVP but needed for production sustainability.

**Independent Test**: Can be tested by creating a delivery with a `created_at` timestamp older than the retention period and verifying the reaper deletes it.

**Acceptance Scenarios**:

1. **Given** a delivery with `created_at` older than `retention_days` (default 90), **When** the retention reaper runs, **Then** the delivery is hard-deleted (deliveries are immutable audit records, not soft-deleted).
2. **Given** the reaper is configured with `retention_days=0`, **When** the reaper runs, **Then** no deliveries are deleted (disabled).

---

### Edge Cases

- What happens when the payload exceeds the maximum size limit (default 1MB)? The system returns 413 Request Entity Too Large and does not store or process the payload.
- What happens when two POSTs arrive simultaneously for the same path? Both are verified independently and stored as separate delivery records. No locking is needed at ingestion time.
- What happens when the signature header format is unrecognized (not Stripe/GitHub/Slack format)? The system attempts verification with the configured provider's method. If the format doesn't match, verification fails → 401.
- What happens when a provider sends a duplicate webhook (same event ID)? The system stores both deliveries but the processing layer should be idempotent — the EventBus event carries the provider's event ID so downstream consumers can deduplicate.
- What happens when the inbound webhook endpoint receives a GET request? The system returns 405 Method Not Allowed (only POST is accepted).
- What happens when the secret is rotated while deliveries are in-flight? In-flight deliveries continue processing with the old payload (already stored). New deliveries must use the new secret for verification.
- What happens when the processing worker publishes an EventBus event but no subscribers are listening? The event is published but no downstream action occurs. This is expected — not all inbound events need outbound webhook delivery.
- What happens when the raw body cannot be parsed as valid JSON? The system stores the raw body anyway (some providers send non-JSON payloads) and processing skips JSON parsing, passing the raw bytes to the event payload.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST provide a public endpoint `POST /webhooks/inbound/:path` that receives inbound webhook payloads without JWT authentication — the signature header IS the authentication.
- **FR-002**: System MUST verify the signature of every incoming webhook using the provider-specific verification method (Stripe: HMAC-SHA256 with `Stripe-Signature` header; GitHub: HMAC-SHA256 with `X-Hub-Signature-256` header; Slack: HMAC-SHA256 with `X-Slack-Signature` header; Custom: configurable header + HMAC-SHA256).
- **FR-003**: System MUST reject incoming webhooks with a 401 response when signature verification fails, and MUST NOT store or process the payload.
- **FR-004**: System MUST enforce replay protection by rejecting webhooks with timestamps older than a configurable tolerance window (default 5 minutes).
- **FR-005**: System MUST return 404 when no active inbound webhook config exists for the given `:path` parameter.
- **FR-006**: System MUST return 413 when the request body exceeds the configured maximum payload size (default 1MB).
- **FR-007**: System MUST store every verified webhook as a delivery record containing: config ID, provider, event type (extracted from payload or headers), raw payload, headers, status (`pending`), and timestamp.
- **FR-008**: System MUST queue verified deliveries for asynchronous processing via a background worker — processing MUST NOT happen in the HTTP handler.
- **FR-009**: System MUST provide authenticated admin endpoints for CRUD operations on inbound webhook configs: create, list, get, update, delete (soft-delete).
- **FR-010**: System MUST provide authenticated admin endpoints for listing deliveries per config and replaying failed deliveries.
- **FR-011**: System MUST generate a unique secret for each inbound webhook config on creation and return it only in the create response (and when the secret is rotated via update).
- **FR-012**: System MUST enforce per-config `active` flag — inactive configs MUST NOT accept incoming webhooks (return 404).
- **FR-013**: System MUST process deliveries asynchronously by parsing the payload, publishing an EventBus event `inbound_webhook.received.<provider>`, and marking the delivery as `completed`.
- **FR-014**: System MUST retry failed deliveries with exponential backoff (1min → 5min → 30min) up to a configurable maximum (default 3 attempts).
- **FR-015**: System MUST run a stuck-delivery reaper that resets deliveries stuck in `processing` status for more than a configurable timeout (default 5 minutes).
- **FR-016**: System MUST run a retention reaper that hard-deletes delivery records older than a configurable retention period (default 90 days).
- **FR-017**: System MUST support organization scoping — inbound webhook configs can be global (org_id = NULL) or org-scoped, and deliveries inherit the config's org scope for EventBus event propagation.
- **FR-018**: System MUST enforce `inbound_webhook:view` and `inbound_webhook:manage` permissions on admin endpoints via Casbin RBAC (not hardcoded role checks).
- **FR-019**: System MUST audit-log all config mutations (create, update, delete, replay) via the existing AuditService.
- **FR-020**: System MUST sanitize error messages in delivery records to prevent leaking internal details (connection strings, stack traces) — follow the same `sanitizeErrorMessage` pattern as the detailed health feature.

### Key Entities *(include if feature involves data)*

- **InboundWebhookConfig**: Configuration for an inbound webhook endpoint. Attributes: ID (UUID), OrganizationID (optional UUID, NULL = global), Name (string), Provider (string: "stripe"/"github"/"slack"/"custom"), Secret (string, hidden in responses), EndpointPath (string, unique, URL-safe), SignatureHeader (string, configurable for custom providers), Events (JSONB array of event types to accept, empty = all), Active (bool), CreatedAt, UpdatedAt, DeletedAt (soft delete).

- **InboundWebhookDelivery**: Immutable record of a received inbound webhook. Attributes: ID (UUID), ConfigID (UUID FK), Provider (string), EventType (string, extracted from payload or headers), Payload (JSONB, raw body), Headers (JSONB, selected headers), Status (string: pending/processing/completed/failed), Attempts (int), Error (string, sanitized), ProcessedAt (*time.Time), CreatedAt (time.Time). NO soft delete — deliveries are immutable audit records.

- **InboundWebhookEvent**: Typed event struct for EventBus publication. Attributes: Type (string: "inbound_webhook.received.<provider>"), DeliveryID (UUID), Provider (string), EventType (string), Payload (any), OrgID (*UUID), Timestamp (time.Time). Has `ToWebhookEvent()` method for EventBus compatibility.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Third-party services (Stripe, GitHub, Slack) can successfully deliver signed webhooks to the API and receive a 200 response within 2 seconds under normal conditions.
- **SC-002**: Operators can identify and replay failed inbound webhook deliveries within 10 seconds of noticing an issue, without accessing the database directly.
- **SC-003**: Invalid or replayed webhook requests are rejected within 500ms (signature verification is fast — no DB write, no queue).
- **SC-004**: The system processes 100 concurrent inbound webhook deliveries without losing any or blocking the HTTP ingestion path.
- **SC-005**: No secrets, connection strings, or credentials appear in any delivery record's error field or API response.
- **SC-006**: Delivery records are automatically cleaned up after the retention period with no manual intervention required.

## Assumptions

- Third-party services send webhooks as HTTP POST with a signature header (Stripe: `Stripe-Signature`, GitHub: `X-Hub-Signature-256`, Slack: `X-Slack-Signature`).
- The signature verification method is provider-specific but always HMAC-SHA256 with a shared secret. The signed payload format differs: Stripe uses `t=<timestamp>,v1=<hex>` over `"{timestamp}.{body}"`, GitHub uses `sha256=<hex>` over the raw body, Slack uses `v0={signature}` over `v0:{timestamp}:{body}`.
- The existing outbound webhook system's signing infrastructure (`webhook_sign.go`, `webhook_signature.go`) can be extended for inbound verification with provider-specific parsing.
- The existing EventBus (`internal/domain/webhook_events.go`) will be used for event publication — no new message broker.
- The existing `AuditService` and `middleware.Audit` pattern will be used for audit logging on admin endpoints.
- Soft deletes apply to `InboundWebhookConfig` (audit trail) but NOT to `InboundWebhookDelivery` (immutable records, hard-deleted by retention reaper).
- The inbound webhook endpoint (`POST /webhooks/inbound/:path`) is public (no JWT) — signature verification is the authentication mechanism. All management endpoints (`/api/v1/inbound-webhooks/*`) require JWT + RBAC.
- Organization scoping follows the existing pattern: `X-Organization-ID` header for admin endpoints, config's `OrganizationID` for delivery event propagation.
- The background worker follows the existing `WebhookWorker` pattern (processLoop, stuck reaper, retention cleanup) rather than reusing the generic `JobWorker` (which is not wired in production).
- Default config: max payload 1MB, retry max 3, retention 90 days, stuck timeout 5 minutes, replay tolerance 5 minutes.