package db

import (
	"database/sql"
	"fmt"
	"log"
	"net/url"
	"time"

	_ "github.com/lib/pq"

	"recomp/backend/internal/config"
)

// Connect establishes a PostgreSQL connection pool using DATABASE_URL or individual DB_* fields.
func Connect(cfg *config.Config) (*sql.DB, error) {
	dsn := cfg.DatabaseURL
	if dsn == "" {
		log.Printf("Connectant a PostgreSQL a %s:%s (bd: %s, usuari: %s)...", cfg.DBHost, cfg.DBPort, cfg.DBName, cfg.DBUser)
		var userInfo *url.Userinfo
		if cfg.DBPassword != "" {
			userInfo = url.UserPassword(cfg.DBUser, cfg.DBPassword)
		} else {
			userInfo = url.User(cfg.DBUser)
		}
		u := &url.URL{
			Scheme:   "postgres",
			User:     userInfo,
			Host:     fmt.Sprintf("%s:%s", cfg.DBHost, cfg.DBPort),
			Path:     cfg.DBName,
			RawQuery: fmt.Sprintf("sslmode=%s", cfg.DBSSLMode),
		}
		dsn = u.String()
	} else {
		log.Println("Connectant a PostgreSQL mitjançant DATABASE_URL...")
	}

	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("error obrint connexió postgres: %w", err)
	}

	conn.SetMaxOpenConns(25)
	conn.SetMaxIdleConns(10)
	conn.SetConnMaxLifetime(15 * time.Minute)

	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("error fent ping a postgres: %w", err)
	}

	return conn, nil
}
