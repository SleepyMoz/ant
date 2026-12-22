package migrations

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant/migrate"
)

// A migration file saved with a UTF-8 byte order mark runs as if the mark were
// not there. The checksum still includes it, so a migration applied before the
// mark was skipped still matches its history.
func TestMigrationWithByteOrderMark(t *testing.T) {
	each(t, func(t *testing.T, p *project) {
		raw := "\xef\xbb\xbfCREATE TABLE bills (id int);"
		p.write("versions/0001_bills.up.sql", raw)

		require.Contains(t, must[V1DB](p, "up"), "Applied 0001_bills")
		require.NotEmpty(t, p.columns("bills"))

		want := migrate.Migration{
			Kind:    migrate.Versioned,
			Version: "0001",
			Name:    "bills",
			SQL:     raw,
		}.Checksum()

		got := scalar[string](
			p,
			"SELECT checksum FROM ant_migrations WHERE version = ?",
			"0001",
		)
		require.Equal(t, want, got, "the checksum is of the file as it was saved")

		t.Run("a code file with a mark runs too", func(t *testing.T) {
			p.write("code/view_bom.sql", "\xef\xbb\xbf"+p.view("v_bom", "SELECT 1 AS n"))
			must[V1DB](p, "up")
			require.NotEmpty(t, p.columns("v_bom"))
		})
	})
}
