---
id: 272
title: "Join row filters apply to links, and Link restores a soft-deleted join row"
area: relations
status: active
tags: [ManyToMany, HasManyThrough, Include, Has, Link, SyncLinks, Toggle, DeletedAt, soft-delete, filters, join-table, pivot]
issues: [633]
related: [44, 64, 182, 229]
changed_by: []
code: [relation_include.go, relation_pivot.go, query_cond.go, query_builder.go, model_config.go, model_schema.go, internal/meta/meta.go]
tests: [tests/features/relations/join_row_filters_test.go, relation_pivot_internal_test.go]
---

# 272. Join row filters apply to links, and Link restores a soft-deleted join row

**In short:** A join row hidden by its model's soft delete or a global filter is not a link in `Include`, `Has`, related aggregates or a join, and a soft-deleted join row is restored when the pair is linked again.

## Decision

When a many-to-many join table, or the middle model of a has-many-through relation, is a registered model, its filters did not reach the reads that go through the join table. A soft-deleted enrollment or one hidden by a global filter still linked a student and a course in `Include` and `Has`, and the middle model's soft delete did not hide a country's posts.

The join model is now recorded on the pivot when the context opens, or when a through relation configures its middle model. Its global filters, the soft delete included, are added to each read through the join table:

- `Include` and `IncludeOne`, with and without `Limit` or `Offset`, filter the join table before pairing keys or numbering rows for each parent.
- `Has`, `HasNone`, the related aggregates and any other condition on the relation add them to the `EXISTS` subquery or subquery expression.
- `Join` and `LeftJoin` of a relation add them to the join table's `ON` clause, so a left join keeps the owner row and leaves the related side empty.

`Link` and `SyncLinks` treat a soft-deleted join row as absent. On conflict with the pair, a database with a conflict update clears `DeletedAt`; `UpdatedAt` moves and the version goes up, as `Restore` does. An active pair is left alone, so repeating `Link` still writes nothing. The soft delete is the last assignment on MySQL and MariaDB, where an `ON DUPLICATE KEY UPDATE` takes no condition and every assignment is a `CASE` that keeps the old value unless the soft delete is set. On SQL Server the `MERGE` gets a matched action with that condition before the insert action. `Toggle` does not count a hidden join row as linked, much as an unlinked pair, and its insert restores a soft-deleted row.

## Rejected alternatives

- Leaving `Link` a no-op on a soft-deleted join row: it returns nil while nothing is linked and the relation still reads empty, which is the bug.
- Inserting a second join row: decision 182 gives a modelled join table a unique key on the pair, so the insert conflicts, and two rows for the same pair would make `Unlink` and `Toggle` ambiguous.
- Restoring rows hidden by other global filters: ant does not know which columns or values make such a row visible, so only the soft delete is restored.
