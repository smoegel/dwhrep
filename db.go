package main

import (
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	go_ora "github.com/sijms/go-ora/v2"
)

func Connect(cfg *Config) (*sql.DB, error) {
	urlOptions := map[string]string{
		"CONNECTION TIMEOUT": fmt.Sprintf("%d", cfg.Database.Timeout),
		"TRACE FILE":         "trace.log",
	}

	tns := cfg.Database.TNS
	if tns == "" {
		return nil, fmt.Errorf("TNS connection string is required in config")
	}

	connStr := go_ora.BuildJDBC(cfg.Database.Username, cfg.Database.Password, tns, urlOptions)
	slog.Debug("connecting to Oracle", "connStr", connStr)

	db, err := sql.Open("oracle", connStr)
	if err != nil {
		return nil, fmt.Errorf("sql.Open error: %w", err)
	}

	if err = db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("db.Ping error: %w", err)
	}

	if cfg.Database.MaxOpenConns > 0 {
		db.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	}
	if cfg.Database.MaxIdleConns > 0 {
		db.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	}
	if cfg.Database.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(time.Duration(cfg.Database.ConnMaxLifetime) * time.Second)
	}
	if cfg.Database.ConnMaxIdleTime > 0 {
		db.SetConnMaxIdleTime(time.Duration(cfg.Database.ConnMaxIdleTime) * time.Second)
	}

	slog.Info("successfully connected to Oracle database")
	return db, nil
}
