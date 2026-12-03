package store

import (
	"crypto/md5"
	"fmt"
	"path/filepath"
	"strings"
)

type pathIDEntry struct {
	libraryID    string
	relativePath string
}

// PathIDIndex preloads existing Comic (id -> libraryId, relativePath) mappings into
// memory so full/incremental library scans resolve legacy-compatible comic IDs in
// O(1) with zero per-file SQLite queries (saving ~2M queries on a 1M-book library).
type PathIDIndex struct {
	entries map[string]pathIDEntry
}

// LoadPathIDIndex loads ID compatibility mappings for the given libraries (plus any
// unassigned libraryId = '' legacy rows). When no libraryIDs are supplied, all Comic
// rows are loaded in one sequential scan.
func LoadPathIDIndex(libraryIDs ...string) (*PathIDIndex, error) {
	idx := &PathIDIndex{entries: make(map[string]pathIDEntry)}
	if db == nil {
		return idx, nil
	}

	if len(libraryIDs) == 0 {
		rows, err := db.Query(`SELECT "id", COALESCE("libraryId", ''), COALESCE("relativePath", '') FROM "Comic"`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id, libID, rel string
			if err := rows.Scan(&id, &libID, &rel); err != nil {
				return nil, err
			}
			idx.entries[id] = pathIDEntry{libraryID: libID, relativePath: rel}
		}
		return idx, rows.Err()
	}

	// Always include unassigned legacy rows (libraryId = '') alongside requested libraries.
	const batchSize = 500
	for start := 0; start < len(libraryIDs); start += batchSize {
		end := start + batchSize
		if end > len(libraryIDs) {
			end = len(libraryIDs)
		}
		batch := libraryIDs[start:end]
		placeholders := make([]string, len(batch))
		args := make([]interface{}, len(batch))
		for i, id := range batch {
			placeholders[i] = "?"
			args[i] = id
		}
		query := `SELECT "id", COALESCE("libraryId", ''), COALESCE("relativePath", '') FROM "Comic" WHERE COALESCE("libraryId", '') = '' OR "libraryId" IN (` + strings.Join(placeholders, ",") + `)`
		rows, err := db.Query(query, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, libID, rel string
			if err := rows.Scan(&id, &libID, &rel); err != nil {
				rows.Close()
				return nil, err
			}
			idx.entries[id] = pathIDEntry{libraryID: libID, relativePath: rel}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return idx, nil
}

// ResolvePathToID produces the exact same ID as PathToID(libraryID, relativePath)
// without executing per-file SQLite queries.
func (idx *PathIDIndex) ResolvePathToID(libraryID, relativePath string) string {
	if idx == nil {
		return PathToID(libraryID, relativePath)
	}

	baseName := filepath.Base(relativePath)
	for _, oldStr := range []string{relativePath, baseName} {
		oldHash := md5.Sum([]byte(oldStr))
		oldID := fmt.Sprintf("%x", oldHash)[:12]
		if existing, ok := idx.entries[oldID]; ok {
			if (existing.libraryID == libraryID || existing.libraryID == "") &&
				(existing.relativePath == relativePath || existing.relativePath == "") {
				return oldID
			}
		}
	}

	if libraryID != "" {
		newHash := md5.Sum([]byte(libraryID + ":" + relativePath))
		return fmt.Sprintf("%x", newHash)[:12]
	}

	newHash := md5.Sum([]byte(relativePath))
	return fmt.Sprintf("%x", newHash)[:12]
}
