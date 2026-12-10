package storage

import (
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestRequireTLS(t *testing.T) {
	for _, tc := range []struct {
		dsn, mode string
		encrypted bool
		refused   bool
	}{
		{dsn: "u:p@tcp(db.internal:3306)/im", encrypted: true},
		{dsn: "u:p@tcp(10.0.0.5:3306)/im", mode: "verify", encrypted: true},
		{dsn: "u:p@tcp(db.internal:3306)/im", mode: "off"},
		{dsn: "u:p@tcp(127.0.0.1:3306)/im"},
		{dsn: "u:p@tcp(localhost:3306)/im"},
		{dsn: "u:p@unix(/run/mysqld.sock)/im"},
		{dsn: "u:p@tcp(db.internal:3306)/im?tls=skip-verify", refused: true},
		{dsn: "u:p@tcp(db.example:3306)/im?tls=skip-verify", mode: "verify", refused: true},
		{dsn: "u:p@tcp(db.internal:3306)/im?tls=skip-verify", mode: "off", encrypted: true},
		{dsn: "u:p@tcp(127.0.0.1:3306)/im?tls=skip-verify", encrypted: true},
		{dsn: "u:p@tcp(db.internal:3306)/im?tls=true", encrypted: true},
		{dsn: "u:p@tcp(db.internal:3306)/im?tls=false", refused: true},
		{dsn: "u:p@tcp(db.internal:3306)/im?tls=preferred", refused: true},
		{dsn: "u:p@tcp(db.internal:3306)/im?tls=false", mode: "off"},
		{dsn: "u:p@tcp(db.internal:3306)/im", mode: "maybe", refused: true},
	} {
		config, err := mysql.ParseDSN(tc.dsn)
		if err != nil {
			t.Fatal(err)
		}
		err = requireTLS(config, tc.mode)
		if (err != nil) != tc.refused || err != nil && !strings.Contains(err.Error(), "IM_MYSQL_TLS") {
			t.Errorf("%s mode %q: error %v", tc.dsn, tc.mode, err)
			continue
		}
		if !tc.refused && (config.TLS != nil) != tc.encrypted {
			t.Errorf("%s mode %q: encrypted %v", tc.dsn, tc.mode, config.TLS != nil)
		}
		if tc.encrypted && config.AllowFallbackToPlaintext {
			t.Errorf("%s mode %q falls back to clear text", tc.dsn, tc.mode)
		}
	}
}
