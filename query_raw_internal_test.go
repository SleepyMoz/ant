package ant

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/internal/exec"
)

// A reader that copies every row must not run for First, which reads one row
// and closes the rest (#629). The pool's driver here has a reader, and First
// must keep the query on database/sql.
func TestRawFirstRunsWhereTheReaderWouldCopyEveryRow(t *testing.T) {
	var read atomic.Bool

	exec.RegisterReader(
		func(d driver.Driver) bool { _, ok := d.(oneRowDriver); return ok },
		func(
			context.Context,
			*sql.Conn,
			bool,
			func() error,
			string,
			[]any,
		) (exec.Rows, bool, error) {
			read.Store(true)

			return nil, false, nil
		},
	)

	db, err := sql.Open("ant-one-row", "")
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	ctx, err := Wrap[oneRowDB](sqlite.Dialect, db)
	require.NoError(t, err)

	one, err := Raw[string](ctx, "SELECT name").First(context.Background())
	require.NoError(t, err)
	require.Equal(t, "some text", *one)
	require.False(t, read.Load(), "First must mark its rows as streaming")
}

type oneRowDB struct{ Context }

func init() { sql.Register("ant-one-row", oneRowDriver{}) }

type oneRowDriver struct{}

func (oneRowDriver) Open(string) (driver.Conn, error) { return oneRowConn{}, nil }

type oneRowConn struct{}

func (oneRowConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (oneRowConn) Close() error                        { return nil }
func (oneRowConn) Begin() (driver.Tx, error)           { return nil, driver.ErrSkip }

func (oneRowConn) QueryContext(
	context.Context,
	string,
	[]driver.NamedValue,
) (driver.Rows, error) {
	return &oneRowRows{}, nil
}

type oneRowRows struct{ done bool }

func (oneRowRows) Columns() []string { return []string{"name"} }
func (oneRowRows) Close() error      { return nil }

func (r *oneRowRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}

	r.done = true
	dest[0] = "some text"

	return nil
}
