//go:build cgo

package gormx

import (
	"errors"

	"github.com/mattn/go-sqlite3"
)

// IsSQLiteBusy identifies temporary SQLite writer contention, including wrapped
// and extended result codes.
func IsSQLiteBusy(err error) bool {
	var sqliteError sqlite3.Error
	return errors.As(err, &sqliteError) && (sqliteError.Code == sqlite3.ErrBusy || sqliteError.Code == sqlite3.ErrLocked)
}
