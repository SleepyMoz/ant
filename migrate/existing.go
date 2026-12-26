package migrate

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/skudra-go/ant/schema"
)

// unrecorded returns an error if the database already has a table that the
// first migration creates, and no record of any versioned migration: it had its
// schema before ant, or its history is gone. up would stop at that table, or
// drop it first where the file says so, as a baseline made from a MySQL dump did
// before adopt left that out, and empty every table (#469). What such a database
// needs is baseline. through is as up takes it.
func (e *engine) unrecorded(
	ctx context.Context,
	q schema.Querier,
	entries []Entry,
	rows []record,
	through string,
) error {
	if slices.ContainsFunc(rows, func(r record) bool { return r.Kind == Versioned }) {
		return nil
	}

	i := slices.IndexFunc(entries, func(entry Entry) bool {
		return entry.Kind == Versioned && entry.migration != nil
	})

	if i < 0 || entries[i].State != Pending || !within(*entries[i].migration, through) {
		return nil
	}

	made := e.creates(entries[i].migration.SQL)
	if len(made) == 0 {
		return nil
	}

	names, err := e.tableNames(ctx, q)
	if err != nil {
		return err
	}

	for _, table := range made {
		if !slices.ContainsFunc(names, func(name string) bool {
			return strings.EqualFold(name, lastName(table.name))
		}) {
			continue
		}

		// A table of that name can be in another schema than the file makes it
		// in, so the server says whether the name as the file writes it is there.
		exists, err := e.hasTable(ctx, q, table)
		if err != nil {
			return err
		}

		if !exists {
			continue
		}

		return fmt.Errorf(
			"%w: %s creates %s, which the database already has. If this database has that "+
				"schema already, record the migration without running it: baseline %s. If an "+
				"earlier run failed and left the table behind, remove what it made first",
			ErrNotBaselined,
			entries[i].ID,
			table.name,
			entries[i].migration.Version,
		)
	}

	return nil
}

// tableNames returns the names of the database's tables, in every schema it
// shows. A dialect of someone else's whose database has no such list gets none.
func (e *engine) tableNames(ctx context.Context, q schema.Querier) ([]string, error) {
	query := "SELECT table_name FROM information_schema.tables"

	if e.d.Name == "sqlite" {
		query = "SELECT name FROM sqlite_master WHERE type = 'table'"
	}

	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, ctx.Err()
	}
	defer rows.Close()

	var out []string

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}

		out = append(out, name)
	}

	return out, rows.Err()
}

// createdTable is a table a script makes: its name as the script writes it,
// and the schemas a SET search_path in the script puts before it, when the
// name is not qualified. A nil path means the script set none, so the
// connection's search path decides.
type createdTable struct {
	name string
	path []string
}

// creates returns the tables a script makes, each as the script writes its
// name. One it makes only if it is missing is left out, as it is no conflict.
func (e *engine) creates(script string) []createdTable {
	var (
		out  []createdTable
		path []string
	)

	for _, statement := range e.d.Runner.Split(e.d, script) {
		statement = unwrapped(statement)

		if p, ok := searchPath(statement); ok {
			path = p

			continue
		}

		rest, ok := afterWords(statement, "CREATE", "TABLE")
		if !ok {
			continue
		}

		if _, ok := afterWords(rest, "IF"); ok {
			continue
		}

		if name := qualifiedName(rest); name != "" {
			if hasSchema(name) {
				out = append(out, createdTable{name: name})
			} else {
				out = append(out, createdTable{name: name, path: path})
			}
		}
	}

	return out
}

// hasTable reports whether the database has the table as the script makes it.
// A table the script does not qualify is looked for in the schemas its
// SET search_path names, in order, when it names any; otherwise the
// connection's search path decides.
func (e *engine) hasTable(ctx context.Context, q schema.Querier, table createdTable) (bool, error) {
	names := []string{table.name}

	if table.path != nil && !hasSchema(table.name) {
		names = nil

		for _, schema := range table.path {
			names = append(names, e.d.Quote(schema)+"."+table.name)
		}
	}

	for _, name := range names {
		found, err := q.QueryContext(ctx, "SELECT 1 FROM "+name+" WHERE 1 = 0")
		if err != nil {
			if ctx.Err() != nil {
				return false, err
			}

			continue
		}

		if err := found.Close(); err != nil {
			return false, err
		}

		return true, nil
	}

	return false, nil
}

// searchPath returns the schemas a SET search_path statement names, and
// reports whether the statement is one. A reset to the default gives a nil
// path and true.
func searchPath(statement string) ([]string, bool) {
	text := strings.TrimSpace(statement)

	if strings.EqualFold(text, "RESET search_path") || strings.EqualFold(text, "RESET ALL") {
		return nil, true
	}

	rest, ok := afterWords(text, "SET")
	if !ok {
		return nil, false
	}

	for _, modifier := range []string{"LOCAL", "SESSION"} {
		if after, ok := afterWords(rest, modifier); ok {
			rest = after

			break
		}
	}

	const word = "search_path"

	rest = strings.TrimSpace(rest)
	if len(rest) < len(word) || !strings.EqualFold(rest[:len(word)], word) {
		return nil, false
	}

	rest = rest[len(word):]
	if rest != "" && !strings.ContainsRune(" \t\r\n=", rune(rest[0])) {
		return nil, false
	}

	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "=") {
		rest = strings.TrimSpace(rest[1:])
	} else if after, ok := afterWords(rest, "TO"); ok {
		rest = after
	} else {
		return nil, false
	}

	if rest == "" {
		return nil, false
	}

	path := []string{}

	for _, item := range strings.Split(rest, ",") {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}

		if strings.EqualFold(name, "DEFAULT") {
			return nil, true
		}

		if unquoted, ok := unquoteIdentifier(name); ok {
			name = unquoted
		} else {
			name = strings.ToLower(name)
		}

		if name == "" {
			continue
		}

		path = append(path, name)
	}

	return path, true
}

// unquoteIdentifier removes the quotes around a quoted identifier or string
// literal, and reports whether name was quoted.
func unquoteIdentifier(name string) (string, bool) {
	if len(name) < 2 {
		return name, false
	}

	quote := name[0]
	if (quote != '"' && quote != '`' && quote != '\'') || name[len(name)-1] != quote {
		return name, false
	}

	inside := name[1 : len(name)-1]
	doubled := string([]byte{quote, quote})

	return strings.ReplaceAll(inside, doubled, string(quote)), true
}

// hasSchema reports whether a table name as written carries a schema.
func hasSchema(name string) bool {
	var closing byte

	for i := range len(name) {
		c := name[i]

		switch {
		case closing != 0:
			if c == closing {
				closing = 0
			}
		case c == '"' || c == '`':
			closing = c
		case c == '[':
			closing = ']'
		case c == '.':
			return true
		}
	}

	return false
}

// afterWords returns what follows words at the start of text, in any case.
func afterWords(text string, words ...string) (string, bool) {
	for _, word := range words {
		text = strings.TrimSpace(text)

		if len(text) <= len(word) || !strings.EqualFold(text[:len(word)], word) ||
			!strings.ContainsRune(" \t\r\n", rune(text[len(word)])) {
			return "", false
		}

		text = text[len(word):]
	}

	return strings.TrimSpace(text), true
}

// qualifiedName returns the name at the start of text, quotes and schema
// included, up to the space or parenthesis after it.
func qualifiedName(text string) string {
	var closing byte

	for i := range len(text) {
		c := text[i]

		switch {
		case closing != 0:
			if c == closing {
				closing = 0
			}
		case c == '"' || c == '`':
			closing = c
		case c == '[':
			closing = ']'
		case strings.IndexByte(" \t\r\n(;", c) >= 0:
			return text[:i]
		}
	}

	if closing != 0 {
		return ""
	}

	return text
}

// lastName returns the last part of a qualified name, without its quotes.
func lastName(name string) string {
	start := 0

	var closing byte

	for i := range len(name) {
		c := name[i]

		switch {
		case closing != 0:
			if c == closing {
				closing = 0
			}
		case c == '"' || c == '`':
			closing = c
		case c == '[':
			closing = ']'
		case c == '.':
			start = i + 1
		}
	}

	last := name[start:]
	if len(last) < 2 {
		return last
	}

	inside := last[1 : len(last)-1]

	switch last[0] {
	case '"', '`':
		return strings.ReplaceAll(inside, last[:1]+last[:1], last[:1])
	case '[':
		return strings.ReplaceAll(inside, "]]", "]")
	}

	return last
}
