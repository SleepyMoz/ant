---
id: 270
title: "Sensitive keys and foreign keys are wrapped when bound"
area: security
status: active
tags: [Sensitive, qb.Secret, redacted, logging, LogValues, Find, FindKey, Reload, DeleteByID, Include, Load]
issues: [638]
related: [68]
changed_by: []
code: [tooling_sensitive.go, query.go, table.go, relation_include.go, track_unit.go]
tests: [tests/features/developer_tooling/sensitive_test.go]
---

# 270. Sensitive keys and foreign keys are wrapped when bound

**In short:** A Sensitive primary key or foreign key passed to a read, a delete, a save check or a relation load is wrapped in qb.Secret, so logs show `[redacted]`.

## Decision

Decision 68 wrapped the values in conditions, but the calls that bind a key from an argument or from an entity did not look at `Field.Sensitive`. `Find`, `FindKey`, `Reload`, `DeleteByID` and the `WHERE` of `SaveChanges` logged a Sensitive primary key in clear. `Include`, `Load`, `LoadOne` and pivot loads logged a Sensitive foreign key, and on PostgreSQL the keys of an `Include` travel as one array, so that shape binds each key hidden too.

`hideKey` and `hiddenKey` wrap a value in `qb.Secret` when its field is Sensitive, and leave a value that is wrapped already alone. `sensitiveLink` reports a link whose local or foreign side is Sensitive, so both sides of a relation hide the keys they send. A test holds every one of those calls on each database. Checking the column at logging time was rejected for the reasons in decision 68.
