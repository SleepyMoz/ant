---
id: 271
title: "An upsert reads back a row by key when the conflict column has no value to match"
area: writes
status: active
tags: [upsert, ON DUPLICATE KEY, LastInsertId, read-back, mysql, mariadb, unique, default, NULL]
issues: [632]
related: [252]
changed_by: []
code: [write_upsert.go]
tests: [tests/conformance/writing/upsert_test.go]
---
# 271. An upsert reads back a row by key when the conflict column has no value to match

**In short:** On MySQL and MariaDB, an `Upsert` whose conflict column is NULL or left to its default reads the stored row back by its primary key, not by a value the row does not have.

## Decision

On PostgreSQL and SQLite an upsert returns the stored row with `RETURNING`, so it has the row without a second query. MySQL and MariaDB have no such clause, so after `INSERT ... ON DUPLICATE KEY UPDATE` ant reads the row back by the conflict's columns.

That read found nothing when a conflict column was NULL, or had a `default=` that the entity left zero and the insert therefore left out. `WHERE unique_col = NULL` matches no row, and the empty value does not match the default the database stored. A NULL conflict column does not stop an insert, so the insert went ahead; the empty read was taken for a skipped write, the upsert returned `ErrNotFound` after rolling back, and nothing was stored (#632).

Such a row is now read back by its primary key. The key is filled from `LastInsertId` when the database has one, and from the entity when it carries its own. A conflict column that holds a value of its own is still matched by that value, as before, so a conflict on a key that the database filled keeps its old path.

The alternatives were to compare the conflict column with `IS NULL`, or to compare it with the default value parsed out of the schema. `IS NULL` misses the case of a column left to its default, and the default may be an expression the schema cannot evaluate. Reading the row by its primary key covers both cases with one query.

An entity whose key is zero and not filled by the database is not covered. Reading it back needs a value the row has; the upsert has none to give.
