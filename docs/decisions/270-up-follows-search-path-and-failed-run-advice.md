---
id: 270
title: "up looks for a first migration's tables in the schema the file sets"
area: migrations
status: active
tags: [adopt, baseline, up, ErrNotBaselined, repair, search_path, schema]
issues: [628]
related: [261]
changed_by: []
code: [migrate/existing.go, migrate/operate.go]
tests: [migrate/internal_test.go, tests/features/migrations/adopt_test.go, tests/features/migrations/up_test.go]
---

# 270. up looks for a first migration's tables in the schema the file sets

**In short:** When the first migration sets its own `search_path`, the existing-table check looks for its unqualified tables in those schemas, and a failed run tells the user to remove what it made before `up` runs it again.

## Decision

The check in decision 261 queried each table name as the file wrote it, so a first migration with `CREATE SCHEMA app; SET search_path = app; CREATE TABLE widgets (...)` collided with `public.widgets` from another application. The check now reads `SET [LOCAL | SESSION] search_path` as it walks the statements and tests an unqualified table in the named schemas, in order, like PostgreSQL resolves it. A qualified name is tested as written, and without a `SET search_path` the connection's search path still decides.

After `repair` clears a failed run, `up` runs the file again from the start. If the failure left tables behind, the baseline advice in `ErrNotBaselined` would record the migration without making the rest of it. Both the `repair` output and `ErrNotBaselined` now say to remove what the failed run made first, before suggesting `baseline` for a database that already had the schema.

## Consequences

- A table that exists only in another schema than the file's `SET search_path` no longer stops `up`.
- `SET search_path` statements with placeholders such as `$user` are tested as literal schema names, so they do not cause a false refusal.
- The `repair` message keeps naming `baseline` for the case where the user finished the migration by hand.
