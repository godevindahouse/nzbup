package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite3"
	_ "github.com/golang-migrate/migrate/v4/source/file" // Register file source driver for golang-migrate.
	_ "github.com/mattn/go-sqlite3"
)

type Models struct {
	Nzbs NzbModel
}

type NzbModel struct {
	DB *sql.DB
}

type Nzb struct {
	ID        string
	GID       string
	ChatID    int64
	UserID    int64
	MessageID int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// New creates a new database connection to an SQLite database.
func NewDB(dbName string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", dbName)
	if err != nil {
		return nil, fmt.Errorf("could not open db: %v", err)
	}

	err = db.PingContext(context.Background())
	if err != nil {
		return nil, fmt.Errorf("could not ping db: %v", err)
	}

	log.Println("Connected to database!")

	return db, nil
}

func NewModels(db *sql.DB) Models {
	return Models{
		Nzbs: NzbModel{DB: db},
	}
}

// Migrate applies database migrations for an sqlite3 database.
// It reads migration files from the designated migration folder and
// ensures the database schema is updated accordingly.
func Migrate(dbName string, db *sql.DB) error {
	driver, err := sqlite3.WithInstance(db, &sqlite3.Config{})
	if err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	migrationFilesPath := fmt.Sprintf("file://%s/migrations", cwd)

	m, err := migrate.NewWithDatabaseInstance(migrationFilesPath, dbName, driver)
	if err != nil {
		return fmt.Errorf("migration initialization failed: %v", err)
	}

	err = m.Up()
	if err != nil && err != migrate.ErrNoChange {
		version, dirty, _ := m.Version()
		if dirty {
			log.Printf("Database is in a dirty state at version %d. Forcing reset...", version)
			_ = m.Force(int(version)) // Reset to last successful version

			// retry migration
			err = m.Up()
			if err != nil && err != migrate.ErrNoChange {
				return fmt.Errorf("migration failed after fixing dirty state: %v", err)
			}
			return nil
		}
		return fmt.Errorf("migration failed: %v", err)
	}

	return nil
}

func (m NzbModel) Add(id, gid string, chatID, userID int64, messageID int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	query := `INSERT INTO nzbup (id, gid, chat_id, user_id, message_id) VALUES (?, ?, ?, ?, ?)`

	_, err := m.DB.ExecContext(ctx, query, id, gid, chatID, userID, messageID)
	if err != nil {
		return err
	}

	return nil
}

func (m NzbModel) GetByGID(gid string) (*Nzb, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	query := `SELECT id, gid, chat_id, user_id, message_id, created_at, updated_at FROM nzbup WHERE gid = ?`

	var nzb Nzb
	err := m.DB.QueryRowContext(ctx, query, gid).Scan(
		&nzb.ID,
		&nzb.GID,
		&nzb.ChatID,
		&nzb.UserID,
		&nzb.MessageID,
		&nzb.CreatedAt,
		&nzb.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("no record found for gid: %s", gid)
		}
		return nil, err
	}

	return &nzb, nil
}
