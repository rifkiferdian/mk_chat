package database

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"time"

	"company-chat/internal/config"
	"github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"
)

func Open(ctx context.Context, cfg config.Database) (*sql.DB, error) {
	dsnConfig := mysql.Config{User: cfg.User, Passwd: cfg.Password, Net: "tcp", Addr: net.JoinHostPort(cfg.Host, cfg.Port), DBName: cfg.Name, ParseTime: true, Loc: time.Local, Collation: "utf8mb4_unicode_ci", Params: map[string]string{"charset": "utf8mb4"}, AllowNativePasswords: true, Timeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	dsn := dsnConfig.FormatDSN()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	pingCtx, cancel := context.WithTimeout(ctx, cfg.QueryTimeout)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect database: %w", err)
	}
	return db, nil
}

func Migrate(db *sql.DB, directory string) error {
	if err := goose.SetDialect("mysql"); err != nil {
		return err
	}
	if err := goose.Up(db, directory); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}
