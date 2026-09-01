# Feature Specification: Soft Delete Recovery

**Feature Branch**: `031-soft-delete-recovery`  
**Created**: 2026-09-02  
**Status**: Draft  
**Input**: User description: "Everything uses soft delete via GORM's `deleted_at`, but there's no "undo" endpoint. Admins need to recover accidentally deleted resources. Since this crosses all domains, we want centralized API. Service: `recovery`. Handler: `recovery`. Request DTOs: `recovery`. Registry: We need registry pattern mapping resource type strings (e.g. `users`, `comments`) to their respective repository interfaces for restoring. Endpoints: `GET /api/v1/recovery/:resource_type` (List soft-deleted resources, Admin only), `POST /api/v1/recovery/:resource_type/:id/restore` (Restore soft-deleted resource, Admin only). Permissions: `recovery:view`, `recovery:manage`. No new database tables or migrations needed, just updating `deleted_at` to null if requested."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Discover and List Soft-Deleted Resources (Priority: P1)

Administrators and support engineers need to view soft-deleted records across different system domains when troubleshooting user mistakes or investigating data loss incidents. They can query soft-deleted records for a specific resource type, inspect deletion dates, review who deleted them if recorded, and paginate through historical deletions.

**Why this priority**: Without the ability to list and inspect soft-deleted entities, administrators cannot identify which records need recovery or locate the relevant entity identifiers.

**Independent Test**: Can be tested by soft-deleting an entity (such as a user or a comment), sending a GET request to `/api/v1/recovery/:resource_type` with `recovery:view` permission, and verifying that the soft-deleted record appears in the paginated response with its deletion timestamp.

**Acceptance Scenarios**:

1. **Given** an authenticated administrator with `recovery:view` permission, **When** they submit `GET /api/v1/recovery/users?page=1&per_page=20`, **Then** the system returns 200 OK with a paginated list of soft-deleted users, including their IDs, basic attributes, and `deleted_at` timestamps.
2. **Given** an authenticated administrator with `recovery:view` permission, **When** they submit `GET /api/v1/recovery/unsupported_resource`, **Then** the system returns 400 Bad Request indicating that the requested resource type is not registered for recovery.
3. **Given** an authenticated user who lacks `recovery:view` permission, **When** they call `GET /api/v1/recovery/:resource_type`, **Then** the system returns 403 Forbidden.
4. **Given** an unauthenticated request, **When** it calls `GET /api/v1/recovery/:resource_type`, **Then** the system returns 401 Unauthorized.
5. **Given** query filters such as `since` or `search`, **When** the administrator queries the endpoint, **Then** the system filters soft-deleted records accordingly.

---

### User Story 2 - Restore a Soft-Deleted Resource (Priority: P1)

Administrators need an immediate undo mechanism to restore accidentally deleted entities. When an administrator requests a restoration for a valid soft-deleted record ID, the system resets the deletion marker, making the entity active and visible across standard domain queries again.

**Why this priority**: Restoring data is the central purpose of this feature. It prevents permanent data loss caused by accidental deletions without requiring direct database access or manual SQL queries.

**Independent Test**: Can be tested by soft-deleting an entity, calling `POST /api/v1/recovery/:resource_type/:id/restore` with `recovery:manage` permission, and verifying that the record is no longer marked deleted and becomes accessible again via normal GET endpoints.

**Acceptance Scenarios**:

1. **Given** a soft-deleted record exists for a registered resource type, **When** an authorized administrator submits `POST /api/v1/recovery/:resource_type/:id/restore`, **Then** the system clears the `deleted_at` timestamp, returns 200 OK with the restored entity representation, and records an audit log entry.
2. **Given** an entity ID that does not exist or is already active (not soft-deleted), **When** an authorized administrator submits `POST /api/v1/recovery/:resource_type/:id/restore`, **Then** the system returns 404 Not Found.
3. **Given** an invalid or malformed identifier format, **When** an administrator submits a restore request, **Then** the system returns 400 Bad Request.
4. **Given** an authenticated user who has `recovery:view` but lacks `recovery:manage` permission, **When** they attempt to restore a resource, **Then** the system returns 403 Forbidden.
5. **Given** a successful restoration, **When** standard API endpoints query the entity, **Then** the entity is returned as an active record.

---

### User Story 3 - Centralized Multi-Domain Registry (Priority: P2)

Developers and maintainers need a clean, decoupled mechanism to register new domain repositories into the recovery engine during application boot. The centralized recovery service interacts with domain repositories through a uniform recovery contract, avoiding tight coupling or cross-domain imports.

**Why this priority**: A centralized registry allows any current or future domain entity to participate in soft-delete recovery without modifying the core recovery handlers or breaking domain boundaries.

**Independent Test**: Can be tested by registering multiple distinct domain adapters (e.g., users, comments, news, media) in the recovery registry and confirming that both listing and restoration endpoints operate properly for each registered type.

**Acceptance Scenarios**:

1. **Given** a newly registered resource adapter in the recovery registry, **When** an administrator queries `GET /api/v1/recovery/:resource_type`, **Then** the recovery service delegates the query to the corresponding adapter and formats the response consistently.
2. **Given** multiple registered resource types, **When** an administrator restores an item from any registered type, **Then** the recovery service invokes the specific repository restore method and returns the updated item.
3. **Given** a request for a resource type string that has not been registered, **When** any recovery endpoint is called, **Then** the system responds with a clear validation error listing or indicating unsupported types.

---

### User Story 4 - Audit Logging and Security Controls (Priority: P2)

Compliance and security officers need full visibility into data recovery operations. Restoring records can change system state and resurrect sensitive accounts or data. Every recovery action must generate an immutable audit log record.

**Why this priority**: Enterprise compliance and security policies require tracking who restored data, which record was restored, and when the operation occurred.

**Independent Test**: Can be tested by restoring a record and verifying that an audit log entry is written containing the actor ID, resource type, resource ID, IP address, and timestamp.

**Acceptance Scenarios**:

1. **Given** an authorized restoration request completes successfully, **When** the audit log is inspected, **Then** an audit record is present with action `recovery.restore`, the target resource type, and the target resource ID.
2. **Given** a failed or rejected restoration attempt due to missing permissions, **When** the request is rejected, **Then** access control logs capture the unauthorized attempt.

---

### User Story 5 - Handling Unique Constraints and Restoration Conflicts (Priority: P3)

When a resource is soft-deleted, another user or process might create a new record that claims previously unique fields (such as a unique username or email). When an administrator attempts to restore the original record, the system must detect the conflict and return an informative error rather than failing with an unhandled database error.

**Why this priority**: Prevents duplicate constraint violations and provides actionable feedback so administrators understand why a record cannot be restored in its current state.

**Independent Test**: Can be tested by soft-deleting a record with a unique field, creating a new active record with the same unique value, attempting to restore the original record, and verifying that the system returns 409 Conflict.

**Acceptance Scenarios**:

1. **Given** a soft-deleted record whose unique attribute is now held by an active record, **When** an administrator calls the restore endpoint, **Then** the system returns 409 Conflict with a message describing the constraint conflict.
2. **Given** a soft-deleted record with no unique conflicts, **When** the administrator calls the restore endpoint, **Then** the record restores cleanly without error.

---

### Edge Cases

- What happens if an administrator tries to restore a record whose parent organization or project is also soft-deleted? The system restores the target record while keeping the parent soft-deleted, or returns an explicit conflict if parent validity is enforced by the domain adapter.
- What happens if the `:id` parameter is not a valid UUID? The handler validates the path parameter before calling the service and returns 400 Bad Request.
- What happens if a database connection or transaction fails midway through restoration? The restoration transaction aborts cleanly, the record remains soft-deleted, and the system returns 500 Internal Server Error.
- What happens if two administrators attempt to restore the same soft-deleted record at the exact same moment? The first request succeeds and restores the record. The second request detects that the record is no longer soft-deleted and returns 404 Not Found or 409 Conflict.
- What happens if a resource type contains thousands of soft-deleted records? The list endpoint enforces maximum page sizes (e.g. 100 items per page) to prevent excessive memory usage or query timeouts.
- What happens if an entity does not support soft delete? Only models with soft-delete capabilities can be registered in the recovery registry. Attempting to register an unsupported model is prevented at application startup.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST provide a centralized recovery service that handles inspection and restoration of soft-deleted records across registered domains.
- **FR-002**: System MUST implement a resource registry that maps resource type string identifiers (such as `users`, `comments`, `news`, `media`, `roles`, `organizations`, `webhooks`, `scheduled_tasks`) to domain-specific recovery repository adapters.
- **FR-003**: System MUST expose `GET /api/v1/recovery/:resource_type` to list soft-deleted records for a given registered resource type with pagination support.
- **FR-004**: System MUST validate that the requested `:resource_type` in `GET /api/v1/recovery/:resource_type` exists in the recovery registry, returning 400 Bad Request when the type is unregistered.
- **FR-005**: System MUST support query parameters for pagination (`page`, `per_page`) and optional filtering (`search`, `since`, `until`) on the list endpoint.
- **FR-006**: System MUST expose `POST /api/v1/recovery/:resource_type/:id/restore` to restore a specified soft-deleted record by its unique identifier.
- **FR-007**: System MUST validate that the `:id` parameter in restoration requests matches a valid UUID format, returning 400 Bad Request on malformed inputs.
- **FR-008**: System MUST clear the soft-delete marker (updating `deleted_at` to null) when executing a restoration request.
- **FR-009**: System MUST return 404 Not Found if the requested record ID does not exist or is not currently in a soft-deleted state.
- **FR-010**: System MUST return 409 Conflict if restoring the record would violate active unique database constraints.
- **FR-011**: System MUST enforce role-based access control requiring `recovery:view` permission for list and inspection operations.
- **FR-012**: System MUST enforce role-based access control requiring `recovery:manage` permission for restoration operations.
- **FR-013**: System MUST generate an audit log entry for every successful restoration, capturing actor details, target resource type, target resource ID, and execution timestamp.
- **FR-014**: System MUST return standard JSON response envelopes for both list and restore operations, including pagination metadata where applicable.
- **FR-015**: System MUST NOT require new database tables or schema migrations for recovery metadata, operating entirely on existing entity tables and their `deleted_at` columns.
- **FR-016**: System MUST support organization-scoped multi-tenancy where applicable, ensuring administrators only view and restore records within their permitted domain scope.

### Key Entities *(include if feature involves data)*

- **Recovery Item Summary**:
  - `id`: Unique identifier of the soft-deleted entity (UUID).
  - `resource_type`: Type identifier matching the registry key (string).
  - `deleted_at`: Timestamp when the record was soft-deleted (timestamp).
  - `data`: Core representation or summary attributes of the deleted entity for identification purposes (structured object).
  - `organization_id`: Tenant organization identifier if the resource is tenant-scoped (UUID, nullable).

- **Restoration Result**:
  - `id`: Identifier of the restored entity (UUID).
  - `resource_type`: Type identifier of the restored entity (string).
  - `restored_at`: Timestamp when restoration completed (timestamp).
  - `restored_by`: User ID of the administrator who executed the restore (UUID).
  - `data`: Complete restored entity representation (structured object).

- **Resource Registry Entry**:
  - `resource_type`: Name of the registered resource type (string, unique).
  - `display_name`: Human-readable label for the resource type (string).
  - `adapter`: Adapter implementation satisfying the standard recovery interface (component reference).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Administrators can search and list soft-deleted resources with response times under 200 milliseconds for standard page sizes.
- **SC-002**: Restoration requests execute and return updated entity state within 150 milliseconds under normal database load.
- **SC-003**: 100% of successful restoration operations create verifiable audit log records.
- **SC-004**: Zero database schema migrations or extra storage tables are needed to support soft-delete recovery across existing domains.
- **SC-005**: 100% of unauthorized requests lacking `recovery:view` or `recovery:manage` permissions are rejected with appropriate HTTP status codes (401 or 403).
- **SC-006**: Adding recovery support to a new domain requires only implementing a repository adapter and registering it in the registry, with zero changes to core recovery handler or service code.

## Assumptions

- Target entities use GORM soft delete conventions with a nullable `deleted_at` timestamp column.
- Hard-deleted records cannot be recovered through this feature because their database rows no longer exist.
- Access to recovery endpoints is restricted to administrative roles via Casbin RBAC permissions `recovery:view` and `recovery:manage`.
- Deletion markers are cleared in place by setting `deleted_at` to null in the existing table rows.
- Default pagination returns 20 items per page with a maximum limit of 100 items per page.
