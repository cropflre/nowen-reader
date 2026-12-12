package store

import (
	"fmt"
	"strings"
)

// DirSnapshot stores the last observed directory modification time and entry count
// for optional incremental directory skipping during large-library scans.
type DirSnapshot struct {
	MtimeNano  int64
	EntryCount int
	HasSubdirs bool
}

func init() {
	Migrations = append(Migrations, Migration{
		Version:     50,
		Description: "Add LibraryDirSnapshot table for incremental directory scanning",
		SQL: `CREATE TABLE IF NOT EXISTS "LibraryDirSnapshot" (
	"libraryId" TEXT NOT NULL,
	"relDir" TEXT NOT NULL,
	"mtimeNano" INTEGER NOT NULL DEFAULT 0,
	"entryCount" INTEGER NOT NULL DEFAULT 0,
	"hasSubdirs" INTEGER NOT NULL DEFAULT 0,
	"updatedAt" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY ("libraryId", "relDir")
);`,
	}, Migration{
		Version:     53,
		Description: "Invalidate image-folder snapshots that may hide nested books",
		SQL:         `DELETE FROM "LibraryDirSnapshot" WHERE "hasSubdirs" = 0;`,
	})
}

// LoadLibraryDirSnapshots loads persisted directory mtime snapshots for a library.
func LoadLibraryDirSnapshots(libraryID string) (map[string]DirSnapshot, error) {
	result := make(map[string]DirSnapshot)
	if db == nil || libraryID == "" {
		return result, nil
	}
	rows, err := db.Query(`SELECT "relDir", "mtimeNano", "entryCount", "hasSubdirs" FROM "LibraryDirSnapshot" WHERE "libraryId" = ?`, libraryID)
	if err != nil {
		// Table may not exist in minimal unit test DBs without RunMigrations
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return result, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var relDir string
		var snap DirSnapshot
		var hasSubdirs int
		if err := rows.Scan(&relDir, &snap.MtimeNano, &snap.EntryCount, &hasSubdirs); err != nil {
			return nil, err
		}
		snap.HasSubdirs = hasSubdirs != 0
		result[relDir] = snap
	}
	return result, rows.Err()
}

// SaveLibraryDirSnapshots replaces persisted directory snapshots for a library in
// bounded 500-row serialized batches so large libraries never hold long write locks.
func SaveLibraryDirSnapshots(libraryID string, snapshots map[string]DirSnapshot) error {
	if db == nil || libraryID == "" {
		return nil
	}
	type row struct {
		relDir string
		snap   DirSnapshot
	}
	items := make([]row, 0, len(snapshots))
	for k, v := range snapshots {
		items = append(items, row{relDir: k, snap: v})
	}

	if err := runSerializedDBWrite("dir-snapshot-clear", func() error {
		_, err := writerDB().Exec(`DELETE FROM "LibraryDirSnapshot" WHERE "libraryId" = ?`, libraryID)
		if err != nil && strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return nil
		}
		return err
	}); err != nil {
		return fmt.Errorf("clear dir snapshots for %s: %w", libraryID, err)
	}

	const batchSize = 500
	for start := 0; start < len(items); start += batchSize {
		end := start + batchSize
		if end > len(items) {
			end = len(items)
		}
		batch := items[start:end]
		if err := runSerializedDBWrite("dir-snapshot-upsert", func() error {
			tx, err := beginImmediateTx()
			if err != nil {
				return err
			}
			defer tx.Rollback()
			stmt, err := tx.Prepare(`INSERT OR REPLACE INTO "LibraryDirSnapshot" ("libraryId", "relDir", "mtimeNano", "entryCount", "hasSubdirs", "updatedAt") VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`)
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "no such table") {
					return nil
				}
				return err
			}
			defer stmt.Close()
			for _, item := range batch {
				hasSub := 0
				if item.snap.HasSubdirs {
					hasSub = 1
				}
				if _, err := stmt.Exec(libraryID, item.relDir, item.snap.MtimeNano, item.snap.EntryCount, hasSub); err != nil {
					return err
				}
			}
			return tx.Commit()
		}); err != nil {
			return fmt.Errorf("save dir snapshots for %s: %w", libraryID, err)
		}
	}
	return nil
}

// ClearLibraryDirSnapshots deletes persisted directory snapshots for a library
// (or all libraries when libraryID is empty).
func ClearLibraryDirSnapshots(libraryID string) error {
	if db == nil {
		return nil
	}
	return runSerializedDBWrite("dir-snapshot-clear", func() error {
		var err error
		if libraryID == "" {
			_, err = writerDB().Exec(`DELETE FROM "LibraryDirSnapshot"`)
		} else {
			_, err = writerDB().Exec(`DELETE FROM "LibraryDirSnapshot" WHERE "libraryId" = ?`, libraryID)
		}
		if err != nil && strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return nil
		}
		return err
	})
}
