package dlock

import (
	"embed"

	goosex "sevenlink.im/pkg/extension/goose"
)

//go:embed sql/sqlite sql/mysql sql/postgres
var migrationsFS embed.FS

func (*Module) MigrationSource() goosex.Source {
	return goosex.Source{FS: migrationsFS, TableName: "goose_dlock"}
}
