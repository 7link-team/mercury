package gormx

import (
	"errors"
	"fmt"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
)

func TestIsTransactionConflictRecognisesWhatTheDatabaseRolledBack(t *testing.T) {
	t.Parallel()

	assert.True(t, IsTransactionConflict(&mysql.MySQLError{Number: 1213}), "mysql deadlock")

	// Wrapping is how these reach a caller: the owner that failed names itself
	// before passing the error on, and the decision to retry is taken further up.
	wrapped := fmt.Errorf("update lease: %w", &mysql.MySQLError{Number: 1213})
	assert.True(t, IsTransactionConflict(wrapped))
}

func TestIsTransactionConflictLeavesEverythingElseAlone(t *testing.T) {
	t.Parallel()

	assert.False(t, IsTransactionConflict(nil))
	assert.False(t, IsTransactionConflict(errors.New("principal is subject to retention")))

	// A lock wait timeout means the other transaction still holds the rows, so
	// an immediate retry queues for the same wait. Reporting it would turn a
	// capacity problem into a silent loop.
	assert.False(t, IsTransactionConflict(&mysql.MySQLError{Number: 1205}), "mysql lock wait timeout")
	assert.False(t, IsTransactionConflict(&mysql.MySQLError{Number: 1062}), "mysql duplicate entry")
}
