//go:build !cgo

package gormx

func IsSQLiteBusy(error) bool { return false }
