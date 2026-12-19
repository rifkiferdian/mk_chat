package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRotateSessionTransfersPushBindingAtomically(t *testing.T) {
	for _, failTransfer := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "rollback"}[failTransfer], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT id,user_id FROM user_sessions").WithArgs("old").WillReturnRows(sqlmock.NewRows([]string{"id", "user_id"}).AddRow(10, 20))
			mock.ExpectExec("UPDATE user_sessions SET revoked_at").WithArgs(uint64(10)).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec("INSERT INTO user_sessions").WillReturnResult(sqlmock.NewResult(11, 1))
			transfer := mock.ExpectExec("UPDATE push_deliveries SET session_id").WithArgs(int64(11), uint64(10), uint64(20))
			if failTransfer {
				transfer.WillReturnError(errors.New("database unavailable"))
				mock.ExpectRollback()
			} else {
				transfer.WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("UPDATE push_devices SET session_id").WithArgs(int64(11), uint64(10), uint64(20)).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			err = NewRepository(db).RotateSession(context.Background(), "old", "new", SessionMeta{}, time.Now().Add(time.Hour))
			if (err != nil) != failTransfer {
				t.Fatalf("rotate: %v", err)
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
