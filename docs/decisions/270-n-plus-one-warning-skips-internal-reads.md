---
id: 270
title: "The N+1 warning skips reads ant runs itself"
area: tooling
status: active
tags: [Diagnostics, RepeatLimit, N+1, Watch, Diagnose, Chunk, Include, read-back]
issues: [639]
related: [212]
changed_by: []
code: [tooling_diagnostics.go, query_paging.go, relation_include.go, track_unit.go, write_upsert.go]
tests: [tests/features/developer_tooling/diagnostics_test.go]
---

# 270. The N+1 warning skips reads ant runs itself

**In short:** A read that ant repeats as part of one operation does not count toward `RepeatLimit`: the later groups of `Chunk` and `ChunkByKey`, the batches of one `Include` when the keys do not fit in one statement, and the read-back of a write.

## Decision

The N+1 check counts statements by their SQL text (decision 212). Some reads that ant runs itself repeat the same text inside one call, so correct code failed the check and `anttest.Isolate` failed the test with advice to "consider Include" that could not help (#639):

- `Chunk` and `ChunkByKey` run the same page query once per group. Ten groups of a query with no offset or seek in its text repeat it ten times.
- `Include` splits the parent keys into batches of `loadSize` and reads each batch with the same text, for example more than 26,000 parents on SQL Server.
- A database without `RETURNING`, such as MySQL, reads back a written row with a `SELECT` of its own: after `Insert`, after an update in `SaveChanges` that has a column the database fills, and in the `Upsert` fallback on MySQL and MariaDB.

Those statements carry a mark in their context, and `diagnostics.After` does not count them for `RepeatLimit` or raise the repeated alert. The budget still includes their time. User statements are unchanged: a `Load` or `Include` loop over single batches still counts, since the batches are marked only when one call splits the keys.

## Consequences

A repeated warning still comes from the statements the application writes, never from the statements ant writes to carry one operation out. The mark is private to the ant package, so a user interceptor that reads the context sees a value it cannot name and nothing else changes.
