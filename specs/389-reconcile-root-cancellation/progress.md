# Ralph Progress Log

Feature: 389-reconcile-root-cancellation
Started: 2026-12-25 16:49:27

---

---
## Iteration 1 - 2026-12-25 16:57
**Work Unit**: Foundational T001 completed
**Tasks Completed**:
- [x] T001: Preserve approved-root cancellation POST provenance and ordered per-root evidence.
**Tasks Remaining in Work Unit**: 0
**Commit**: This work-unit commit
**Files Changed**:
- `internal/domain/processinstance.go`
- `internal/services/common/process_instance_cancel_request_failure.go`
- `internal/services/processinstance/bulk{,_test}.go`
- `internal/services/processinstance/{v89,v810}/service{,_test}.go`
- `specs/389-reconcile-root-cancellation/{tasks,ralph-memory,progress}.md`
**Learnings**:
- Typed per-root provenance preserves the backend class and keeps eligible failures from triggering fail-fast; the existing purge coordinator has not switched runners.
- Formatting, the exact T001 test selector, and `go test -race ./internal/services/processinstance/... ./internal/services/ops -count=1` passed using isolated fixtures. A session-local Go 1.26.10 toolchain mirror supplied the missing `vet`; no live validation ran.
---
