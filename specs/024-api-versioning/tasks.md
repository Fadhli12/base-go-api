# Tasks: API Versioning (024)

**Input**: Design documents from `/specs/024-api-versioning/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/versioning-middleware.md

**Tests**: Not explicitly requested in the specification. Test tasks are included for unit tests per project convention (80%+ coverage requirement) but integration tests are deferred to Phase 5.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3, US4)
- Include exact file paths in descriptions

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Create the config struct and wire it into the existing configuration system

- [x] T001 Create `internal/config/versioning.go` — VersioningConfig struct with mapstructure tags, env var defaults, IsDeprecated(), GetDeprecatedAt() helper methods per contracts/versioning-middleware.md
- [x] T002 Modify `internal/config/config.go` — Add `Versioning VersioningConfig` field to Config struct and add parseVersioningConfig() function following existing pattern (e.g., SSRFConfig, IdempotencyConfig)

**Checkpoint**: Config foundation ready — VersioningConfig can be parsed from environment variables

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core response envelope change that ALL user stories depend on

**⛔ CRITICAL**: No user story work can begin until this phase is complete

- [x] T003 Modify `internal/http/response/envelope.go` — Add `APIVersion string `json:"api_version,omitempty"`` field to Meta struct, update SuccessWithContext() and ErrorWithContext() to populate ApiVersion from Echo context via middleware.GetAPIVersion(c), default to "v1" when no context value
- [x] T004 [P] Create `internal/http/middleware/api_version.go` — APIVersionConfig struct, APIVersion() middleware function that sets api_version in Echo context and X-API-Version response header per contracts/versioning-middleware.md, GetAPIVersion() helper function
- [x] T005 Unit test `internal/http/middleware/api_version_test.go` — Test APIVersion middleware: context value set, header set, header disabled, default version fallback

**Checkpoint**: Foundation ready — Meta.ApiVersion in envelope, APIVersion middleware functional, GetAPIVersion() helper available

---

## Phase 3: User Story 1 — API Consumer Receives Deprecation Notice (Priority: P1) 🏆 MVP

**Goal**: When v1 is configured as deprecated, every response from v1 endpoints includes RFC 8594-compliant Deprecation, Sunset, and Link headers

**Independent Test**: Configure v1 as deprecated with API_DEPRECATED_VERSIONS=v1 and make a GET request to /api/v1/users — verify Deprecation, Sunset, and Link headers are present

### Implementation for User Story 1

- [x] T006 Create `internal/http/middleware/api_version_deprecation.go` — DeprecationConfig struct, DeprecationHeaders() middleware per contracts/versioning-middleware.md: adds Deprecation header (@unix_timestamp or "true"), Sunset header (HTTP-date, conditional), Link header (rel="deprecation", conditional)
- [x] T007 [US1] Unit test `internal/http/middleware/api_version_deprecation_test.go` — Test: deprecated version adds all headers, non-deprecated adds none, sunset-date-only (no deprecation timestamp) edge case, empty migration URL (no Link header), sunset date zero value (no Sunset header)

**Checkpoint**: User Story 1 complete — deprecation headers visible on v1 responses when configured

---

## Phase 3b: User Story 2 — API Consumer Gets 410 Gone After Sunset (Priority: P2)

**Goal**: After v1 sunset date passes, all v1 requests return 410 Gone with JSON error body containing migration guide

**Independent Test**: Set API_SUNSET_DATE to a past date and API_SUNSET_ENFORCE=true, make any request to /api/v1/ — verify 410 Gone response with API_SUNSET error code

### Implementation for User Story 2

- [x] T008 Create `internal/http/middleware/api_version_sunset.go` — SunsetConfig struct, SunsetEnforcement() middleware per contracts/versioning-middleware.md: short-circuits with 410 Gone when current time past sunset date, returns JSON error envelope with code "API_SUNSET" and migration_guide URL
- [x] T009 [US2] Unit test `internal/http/middleware/api_version_sunset_test.go` — Test: past sunset returns 410 Gone with correct JSON body, future sunset passes through, sunset enforce disabled passes through, zero sunset date passes through, sunset date exactly now returns 410 (inclusive)

**Checkpoint**: User Story 2 complete — sunset enforcement blocks expired API versions

---

## Phase 4: User Story 3 — Platform Engineer Creates v2 Route Group (Priority: P3)

**Goal**: v2 route group exists with its own health endpoint and version context, demonstrating the versioning infrastructure works for multiple concurrent versions

**Independent Test**: Make a request to /api/v2/healthz — verify X-API-Version: v2 header and api_version: "v2" in response

### Implementation for User Story 3

- [x] T010 Modify `internal/http/server.go` — Wire versioning middleware chain onto v1 group (APIVersion → conditional DeprecationHeaders → conditional SunsetEnforcement) per contracts/versioning-middleware.md, create v2 route group with APIVersion middleware and /healthz endpoint, add all 4 versioning headers (X-API-Version, Deprecation, Sunset, Link) to CORS Access-Control-Expose-Headers per CL-002
- [x] T011 [US3] Modify `cmd/api/main.go` — Pass VersioningConfig to server setup, update Swagger config for version annotation if applicable
- [x] T012 [US3] Update existing tests in `internal/http/server_test.go` or create new tests — Verify v1 routes still work unchanged (regression), v2 healthz returns X-API-Version: v2, v1 with deprecation config returns correct headers, v1 with sunset past returns 410 Gone (merged into T015 integration tests)

**Checkpoint**: User Story 3 complete — both v1 and v2 route groups work, middleware chain correct

---

## Phase 5: User Story 4 — API Consumer Sees Version in Response Metadata (Priority: P4)

**Goal**: Every JSON response under /api/{version}/ includes api_version in the meta envelope

**Independent Test**: Make a request to any v1 endpoint — verify response body contains `"meta": {"api_version": "v1", ...}`

### Implementation for User Story 4

- [x] T013 [US4] Unit test `internal/http/response/envelope_test.go` — Test SuccessWithContext populates ApiVersion from context, Test ErrorWithContext populates ApiVersion from context, Test default "v1" when no context, Test omitempty behavior (empty string omits field)
- [x] T014 [US4] Verify integration: Make request to v1 endpoint and v2 /healthz — confirm api_version appears in both response envelopes with correct values (covered by integration tests T015)

**Checkpoint**: User Story 4 complete — api_version in response meta for all versioned routes

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Integration tests, documentation updates, and final validation

- [x] T015 Create `tests/integration/api_version_test.go` — Integration tests: v1 routes unchanged (regression), deprecation headers present when configured, 410 Gone after sunset, v2 healthz with version header, api_version in response envelope, CORS expose-headers contains versioning headers
- [x] T016 [P] Update `docs/FEATURE_STATUS.md` — Add API Versioning section with status, env vars, endpoints
- [x] T017 [P] Update `AGENTS.md` — Add API Versioning to WHERE TO LOOK table and CODE MAP table with key structs and locations
- [x] T018 Run `make lint` and `make test` — Verify no lint errors and all tests pass including new ones (go build ✅, unit tests ✅, go vet: pre-existing error only)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately
- **Foundational (Phase 2)**: Depends on Phase 1 (VersioningConfig must exist for T004, T005)
- **US1 (Phase 3)**: Depends on Phase 2 (needs APIVersion middleware context, needs Meta.ApiVersion in envelope)
- **US2 (Phase 3b)**: Depends on Phase 2 (needs APIVersion context for 410 error envelope), can start in parallel with US1
- **US3 (Phase 4)**: Depends on US1 + US2 (wires all middleware into server.go)
- **US4 (Phase 5)**: Depends on Phase 2 (Meta struct already modified), can start after Phase 2 but testing after Phase 4
- **Polish (Phase 6)**: Depends on all user stories complete

### User Story Dependencies

```
Phase 1 (Setup)
    │
    ▼
Phase 2 (Foundational) ─── Meta.ApiVersion + APIVersion middleware
    │
    ├──▶ US1 (Phase 3) ─── DeprecationHeaders middleware ─┐
    │                                                       │
    ├──▶ US2 (Phase 3b) ── SunsetEnforcement middleware ───┤
    │                                                       │
    │                        ┌──────────────────────────────┘
    │                        ▼
    └──▶ US4 (Phase 5) ─── Envelope tests (can overlap)
                             │
                             ▼
                     US3 (Phase 4) ─── Server wiring (integrates US1+US2)
                             │
                             ▼
                     Phase 6 (Polish) ─── Integration tests + docs
```

### Parallel Opportunities

- **Phase 1**: T001 and T002 are sequential (T002 needs T001's struct)
- **Phase 2**: T003 and T004 can run in parallel (different files)
- **US1 + US2**: T006+T007 and T008+T009 can run in parallel (different files, no shared state)
- **US4 tests**: T013 can start after Phase 2 (needs Meta struct)
- **Phase 6**: T016 and T017 can run in parallel (different files)

---

## Parallel Example: Phase 2 (Foundational)

```bash
# These can run simultaneously — different files, no shared dependencies:
Task T003: "Modify internal/http/response/envelope.go"
Task T004: "Create internal/http/middleware/api_version.go"

# After both complete:
Task T005: "Unit test internal/http/middleware/api_version_test.go"
```

## Parallel Example: US1 + US2

```bash
# These can run simultaneously — different files, no shared state:
Task T006: "Create internal/http/middleware/api_version_deprecation.go"
Task T008: "Create internal/http/middleware/api_version_sunset.go"

# Their tests can also run in parallel:
Task T007: "Unit test deprecation middleware"
Task T009: "Unit test sunset middleware"
```

---

## Implementation Strategy

### MVP First (User Stories 1-2 + Foundation)

1. Complete Phase 1: Setup (VersioningConfig)
2. Complete Phase 2: Foundational (Meta.ApiVersion + APIVersion middleware)
3. Complete Phase 3: US1 (Deprecation headers)
4. Complete Phase 3b: US2 (Sunset enforcement)
5. **STOP and VALIDATE**: Test deprecation headers + 410 Gone independently
6. Deploy/demo — consumers can now see deprecation signals

### Incremental Delivery

1. Setup + Foundation → Config and envelope ready
2. Add US1 → Deprecation headers visible (MVP core!)
3. Add US2 → Sunset 410 Gone enforcement
4. Add US3 → v2 route group wired, CORS updated (full integration)
5. Add US4 → api_version in response body (convenience feature)
6. Each story adds value without breaking previous stories

---

## Notes

- [P] tasks = different files, no dependencies, can run in parallel
- [Story] label maps task to specific user story for traceability
- Each user story should be independently completable and testable
- No database migration needed — purely middleware/config/routing
- CORS expose-headers change (CL-002) is in T010 (server wiring)
- Commit guidelines follow plan.md phase commits
- Existing v1 routes MUST remain unchanged when no deprecation is configured (FR-009)