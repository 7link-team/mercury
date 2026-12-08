package gormx

import (
	"errors"

	"github.com/go-sql-driver/mysql"
)

const mysqlDeadlock = 1213

// IsTransactionConflict reports whether a transaction was aborted by the
// database to resolve contention rather than because the work was wrong.
//
// The distinction matters because the two need opposite handling. A business
// refusal is deterministic and repeating it changes nothing. A conflict is the
// database saying two transactions wanted the same rows in incompatible orders
// and it picked one to roll back; which one it picks is not something the
// application decides, so a transaction that is correct in isolation can lose
// purely because of what else was running at the time.
//
// It deliberately does not report lock-wait timeouts. A timeout means the other
// transaction is still holding what this one wants, so retrying immediately
// walks into the same wait; that is a capacity or a long-transaction problem,
// and treating it as retryable would bury it.
func IsTransactionConflict(err error) bool {
	var mysqlError *mysql.MySQLError
	return errors.As(err, &mysqlError) && mysqlError.Number == mysqlDeadlock
}
