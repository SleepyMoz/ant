---
id: 270
title: "A leading byte order mark is skipped"
area: migrations
status: active
tags: [RawFile, Checksum, Migration, adopt, BOM, UTF-8, UTF-16]
issues: [642]
related: []
changed_by: []
code: [query_raw.go, migrate/migration.go, migrate/engine.go, migrate/generate.go]
tests: [tests/features/querying/raw_file_test.go, tests/features/migrations/bom_test.go, tests/features/migrations/adopt_test.go]
---

# 270. A leading byte order mark is skipped

**In short:** A UTF-8 byte order mark before a raw query, migration or adopted dump is not sent to the database, and a UTF-16 dump is refused.

## Decision

Some Windows editors save a UTF-8 file with a byte order mark before the first character. `ant.RawFile` removes it before sending the statement. A migration file keeps the mark in its text and checksum, so a migration applied before the mark was skipped still matches its history, but the mark is removed from the script used for directives, checks, splitting and running. `adopt` removes it from the dump it reads.

A dump saved as UTF-16, which Windows PowerShell writes by default, is refused by `adopt` with `ErrBadMigration` and a message that says to save it as UTF-8. Decoding it was rejected because the dump's statements and meta commands are already written for UTF-8, and a silent conversion could hide other encoding damage.
