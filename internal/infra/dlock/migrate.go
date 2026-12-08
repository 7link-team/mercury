package dlock

import (
	"embed"

	goosex "sevenlink.im/pkg/extension/goose"
)

//go:embed sql/mysql
var migrationsFS embed.FS

func (*Module) MigrationSource() goosex.Source {
	return goosex.Source{FS: migrationsFS, TableName: "goose_dlock"}
}
