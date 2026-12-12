package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"time"
)

// ResetLocalAdminPassword updates one existing administrator in a local SQLite database.
// Recovery opens the database without running server initialization or schema migrations.
func ResetLocalAdminPassword(dbPath, username, hashedPassword string) (string, error) {
	absolutePath, err := filepath.Abs(dbPath)
	if err != nil {
		return "", fmt.Errorf("resolve database path: %w", err)
	}
	escapedPath := (&url.URL{Path: filepath.ToSlash(absolutePath)}).EscapedPath()
	// SQLite's read-write mode refuses to create a database at a mistyped path.
	database, err := sql.Open("sqlite", buildSQLiteDSN(escapedPath, true)+"&mode=rw")
	if err != nil {
		return "", fmt.Errorf("open existing database: %w", err)
	}
	defer database.Close()

	tx, err := database.Begin()
	if err != nil {
		return "", fmt.Errorf("open existing database %q: %w", absolutePath, err)
	}
	defer tx.Rollback()

	var id, admin string
	var count int
	err = tx.QueryRow(`SELECT "id", "username", COUNT(*) OVER () FROM "User"
		WHERE "role" = 'admin' AND (? = '' OR "username" = ?) LIMIT 1`, username, username).Scan(&id, &admin, &count)
	if errors.Is(err, sql.ErrNoRows) {
		if username == "" {
			return "", errors.New("no administrator account found in this database")
		}
		return "", fmt.Errorf("administrator %q not found in this database", username)
	}
	if err != nil {
		return "", fmt.Errorf("find administrator: %w", err)
	}
	if count != 1 {
		return "", errors.New("multiple administrators found; specify the account with --username")
	}

	if _, err := tx.Exec(`UPDATE "User" SET "password" = ?, "updatedAt" = ? WHERE "id" = ?`, hashedPassword, time.Now(), id); err != nil {
		return "", fmt.Errorf("update administrator password: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM "UserSession" WHERE "userId" = ?`, id); err != nil {
		return "", fmt.Errorf("revoke existing sessions: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("save password recovery: %w", err)
	}
	return admin, nil
}
