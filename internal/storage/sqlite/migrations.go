package sqlite

import (
	"embed"

	"github.com/pressly/goose/v3"
)

// embeddedMigrations contains the native flow SQL schema migrations.
//
//go:embed migrations/*.sql
var embeddedMigrations embed.FS

// goMigrations returns the migrations SQL cannot express. They are given to
// the store's own provider: the goose global registry is shared by the whole
// process, so a host program that also uses goose would see them.
func goMigrations() []*goose.Migration {
	return []*goose.Migration{
		goose.NewGoMigration(19,
			&goose.GoFunc{RunTx: upSessionNotesToDumps},
			&goose.GoFunc{RunTx: downSessionNotesToDumps},
		),
	}
}
