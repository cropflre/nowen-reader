package store

import (
	"fmt"
	"strings"
	"sync"
)

// libraryCountCacheRow stores materialized per-library physical & logical shelf counts
// alongside fast-path flags for series/edition collapsing.
type libraryCountCacheRow struct {
	LibraryID         string
	Enabled           bool
	ComicCount        int
	ComicTypeCount    int
	NovelCount        int
	ShelfCount        int
	HasActiveSeries   bool
	HasAnySeriesItem  bool
	HasAnyEditionItem bool
	Dirty             int
}

var libraryCountRefreshMu sync.Mutex

func init() {
	Migrations = append(Migrations, Migration{
		Version:     52,
		Description: "Add materialized LibraryCountCache table and low-overhead dirty triggers",
		SQL: strings.Join([]string{
			`CREATE TABLE IF NOT EXISTS "LibraryCountCache" (
	"libraryId" TEXT NOT NULL PRIMARY KEY,
	"comicCount" INTEGER NOT NULL DEFAULT 0,
	"comicTypeCount" INTEGER NOT NULL DEFAULT 0,
	"novelCount" INTEGER NOT NULL DEFAULT 0,
	"shelfCount" INTEGER NOT NULL DEFAULT 0,
	"hasActiveSeries" INTEGER NOT NULL DEFAULT 0,
	"hasAnySeriesItem" INTEGER NOT NULL DEFAULT 0,
	"hasAnyEditionItem" INTEGER NOT NULL DEFAULT 0,
	"dirty" INTEGER NOT NULL DEFAULT 1,
	"updatedAt" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);`,
			`INSERT OR IGNORE INTO "LibraryCountCache" ("libraryId", "dirty") SELECT "id", 1 FROM "Library";`,
			// 3-state dirty machine: 0=clean, 1=dirty, 2=refreshing.
			// WHEN guards ensure bulk inserts/deletes write at most ONCE per library per batch.
			`DROP TRIGGER IF EXISTS "trg_lcc_library_ai";`,
			`CREATE TRIGGER "trg_lcc_library_ai" AFTER INSERT ON "Library" BEGIN INSERT OR IGNORE INTO "LibraryCountCache" ("libraryId", "dirty") VALUES (NEW."id", 1); END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_library_ad";`,
			`CREATE TRIGGER "trg_lcc_library_ad" AFTER DELETE ON "Library" BEGIN DELETE FROM "LibraryCountCache" WHERE "libraryId" = OLD."id"; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_library_au";`,
			`CREATE TRIGGER "trg_lcc_library_au" AFTER UPDATE OF "seriesDepth", "type", "enabled" ON "Library" WHEN OLD."seriesDepth" IS NOT NEW."seriesDepth" OR OLD."type" IS NOT NEW."type" OR OLD."enabled" IS NOT NEW."enabled" BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" = NEW."id" AND "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_comic_ai";`,
			`CREATE TRIGGER "trg_lcc_comic_ai" AFTER INSERT ON "Comic" WHEN NEW."libraryId" != '' AND EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "libraryId" = NEW."libraryId" AND "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" = NEW."libraryId" AND "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_comic_ad";`,
			`CREATE TRIGGER "trg_lcc_comic_ad" AFTER DELETE ON "Comic" WHEN OLD."libraryId" != '' AND EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "libraryId" = OLD."libraryId" AND "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" = OLD."libraryId" AND "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_comic_au";`,
			`CREATE TRIGGER "trg_lcc_comic_au" AFTER UPDATE OF "libraryId", "type" ON "Comic" WHEN (OLD."libraryId" IS NOT NEW."libraryId" OR OLD."type" IS NOT NEW."type") AND EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "libraryId" IN (OLD."libraryId", NEW."libraryId") AND "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" IN (OLD."libraryId", NEW."libraryId") AND "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_series_ai";`,
			`CREATE TRIGGER "trg_lcc_series_ai" AFTER INSERT ON "ComicSeries" WHEN EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "libraryId" = NEW."libraryId" AND "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" = NEW."libraryId" AND "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_series_ad";`,
			`CREATE TRIGGER "trg_lcc_series_ad" AFTER DELETE ON "ComicSeries" WHEN EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "libraryId" = OLD."libraryId" AND "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" = OLD."libraryId" AND "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_series_au";`,
			`CREATE TRIGGER "trg_lcc_series_au" AFTER UPDATE OF "libraryId" ON "ComicSeries" WHEN OLD."libraryId" IS NOT NEW."libraryId" AND EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "libraryId" IN (OLD."libraryId", NEW."libraryId") AND "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" IN (OLD."libraryId", NEW."libraryId") AND "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_series_item_ai";`,
			`CREATE TRIGGER "trg_lcc_series_item_ai" AFTER INSERT ON "ComicSeriesItem" WHEN EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" IN (SELECT "libraryId" FROM "ComicSeries" WHERE "id" = NEW."seriesId") AND "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_series_item_ad";`,
			`CREATE TRIGGER "trg_lcc_series_item_ad" AFTER DELETE ON "ComicSeriesItem" WHEN EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" IN (SELECT "libraryId" FROM "ComicSeries" WHERE "id" = OLD."seriesId") AND "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_series_item_au";`,
			`CREATE TRIGGER "trg_lcc_series_item_au" AFTER UPDATE OF "seriesId", "comicId" ON "ComicSeriesItem" WHEN EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" IN (SELECT "libraryId" FROM "ComicSeries" WHERE "id" IN (OLD."seriesId", NEW."seriesId")) AND "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_edition_item_ai";`,
			`CREATE TRIGGER "trg_lcc_edition_item_ai" AFTER INSERT ON "BookEditionItem" WHEN EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_edition_item_ad";`,
			`CREATE TRIGGER "trg_lcc_edition_item_ad" AFTER DELETE ON "BookEditionItem" WHEN EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "dirty" != 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_edition_item_au";`,
			`CREATE TRIGGER "trg_lcc_edition_item_au" AFTER UPDATE OF "groupId", "comicId" ON "BookEditionItem" WHEN EXISTS (SELECT 1 FROM "LibraryCountCache" WHERE "dirty" != 1) BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "dirty" != 1; END;`,
		}, "\n"),
	})
}

// InvalidateLibraryCountCache marks one or more libraries (or all libraries when empty)
// as needing count refresh. Normally triggers maintain dirty state automatically.
func InvalidateLibraryCountCache(libraryIDs ...string) error {
	if db == nil {
		return nil
	}
	return runSerializedDBWrite("library-count-invalidate", func() error {
		if len(libraryIDs) == 0 {
			_, err := writerDB().Exec(`UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "dirty" != 1`)
			if err != nil && isMissingTableError(err) {
				return nil
			}
			return err
		}
		for start := 0; start < len(libraryIDs); start += seriesMembershipBatchSize {
			end := start + seriesMembershipBatchSize
			if end > len(libraryIDs) {
				end = len(libraryIDs)
			}
			batch := libraryIDs[start:end]
			ph := make([]string, len(batch))
			args := make([]interface{}, len(batch))
			for i, id := range batch {
				ph[i] = "?"
				args[i] = id
			}
			_, err := writerDB().Exec(
				`UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" IN (`+strings.Join(ph, ",")+`) AND "dirty" != 1`,
				args...,
			)
			if err != nil {
				if isMissingTableError(err) {
					return nil
				}
				return err
			}
		}
		return nil
	})
}

func readLibraryCountCacheRows(libraryIDs []string) (map[string]libraryCountCacheRow, []string, bool, error) {
	result := make(map[string]libraryCountCacheRow)
	var dirtyIDs []string

	queryBatch := func(batch []string) (bool, error) {
		var query string
		var args []interface{}
		baseSelect := `SELECT l."id", COALESCE(l."enabled", 1),
			COALESCE(c."comicCount", 0), COALESCE(c."comicTypeCount", 0), COALESCE(c."novelCount", 0),
			COALESCE(c."shelfCount", 0), COALESCE(c."hasActiveSeries", 0),
			COALESCE(c."hasAnySeriesItem", 0), COALESCE(c."hasAnyEditionItem", 0),
			CASE WHEN c."libraryId" IS NULL THEN 1 ELSE COALESCE(c."dirty", 1) END
		FROM "Library" l
		LEFT JOIN "LibraryCountCache" c ON c."libraryId" = l."id"`
		if len(batch) == 0 {
			query = baseSelect
		} else {
			ph := make([]string, len(batch))
			args = make([]interface{}, len(batch))
			for i, id := range batch {
				ph[i] = "?"
				args[i] = id
			}
			query = baseSelect + ` WHERE l."id" IN (` + strings.Join(ph, ",") + `)`
		}

		rows, err := db.Query(query, args...)
		if err != nil {
			if isMissingTableError(err) {
				return false, nil
			}
			return false, err
		}
		defer rows.Close()

		for rows.Next() {
			var r libraryCountCacheRow
			var enabledInt, hasActiveSeries, hasAnySeries, hasAnyEdition int
			if err := rows.Scan(
				&r.LibraryID, &enabledInt,
				&r.ComicCount, &r.ComicTypeCount, &r.NovelCount,
				&r.ShelfCount, &hasActiveSeries,
				&hasAnySeries, &hasAnyEdition, &r.Dirty,
			); err != nil {
				return false, err
			}
			r.Enabled = enabledInt != 0
			r.HasActiveSeries = hasActiveSeries != 0
			r.HasAnySeriesItem = hasAnySeries != 0
			r.HasAnyEditionItem = hasAnyEdition != 0
			result[r.LibraryID] = r
			if r.Dirty != 0 {
				dirtyIDs = append(dirtyIDs, r.LibraryID)
			}
		}
		return true, rows.Err()
	}

	if len(libraryIDs) == 0 {
		ok, err := queryBatch(nil)
		return result, dirtyIDs, ok, err
	}

	for start := 0; start < len(libraryIDs); start += seriesMembershipBatchSize {
		end := start + seriesMembershipBatchSize
		if end > len(libraryIDs) {
			end = len(libraryIDs)
		}
		ok, err := queryBatch(libraryIDs[start:end])
		if err != nil || !ok {
			return nil, nil, ok, err
		}
	}
	return result, dirtyIDs, true, nil
}

// ensureLibraryCountCacheFresh returns up-to-date materialized count rows for the
// requested libraries (or all libraries when libraryIDs is empty).
// Returns cacheOK=false when the LibraryCountCache table has not been migrated yet.
func ensureLibraryCountCacheFresh(libraryIDs []string) (map[string]libraryCountCacheRow, bool, error) {
	if db == nil {
		return nil, false, nil
	}

	rows, dirtyIDs, ok, err := readLibraryCountCacheRows(libraryIDs)
	if err != nil || !ok {
		return nil, ok, err
	}
	if len(dirtyIDs) == 0 {
		return rows, true, nil
	}

	libraryCountRefreshMu.Lock()
	defer libraryCountRefreshMu.Unlock()

	// Re-check dirty status under mutex to avoid redundant recomputations across concurrent callers.
	refreshedRows, stillDirty, ok, err := readLibraryCountCacheRows(dirtyIDs)
	if err != nil || !ok {
		return nil, ok, err
	}
	for id, r := range refreshedRows {
		rows[id] = r
	}
	if len(stillDirty) == 0 {
		return rows, true, nil
	}

	// Step 1: transition dirty -> 2 (refreshing) so any concurrent write flips it back to 1.
	if err := runSerializedDBWrite("library-count-mark-refreshing", func() error {
		tx, err := beginImmediateTx()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, id := range stillDirty {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO "LibraryCountCache" ("libraryId", "dirty") SELECT "id", 1 FROM "Library" WHERE "id" = ?`, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE "LibraryCountCache" SET "dirty" = 2 WHERE "libraryId" = ? AND "dirty" != 0`, id); err != nil {
				return err
			}
		}
		return tx.Commit()
	}); err != nil {
		return nil, false, err
	}

	// Step 2: compute exact aggregates strictly for stillDirty libraries without holding the write lock.
	computed, err := computeLibraryCountCacheForIDs(stillDirty)
	if err != nil {
		return nil, false, err
	}

	// Step 3: commit computed values only for libraries still in state dirty=2 (no concurrent mutation).
	if err := runSerializedDBWrite("library-count-commit", func() error {
		tx, err := beginImmediateTx()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		stmt, err := tx.Prepare(`UPDATE "LibraryCountCache"
			SET "comicCount" = ?, "comicTypeCount" = ?, "novelCount" = ?, "shelfCount" = ?,
			    "hasActiveSeries" = ?, "hasAnySeriesItem" = ?, "hasAnyEditionItem" = ?,
			    "dirty" = 0, "updatedAt" = CURRENT_TIMESTAMP
			WHERE "libraryId" = ? AND "dirty" = 2`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, id := range stillDirty {
			c := computed[id]
			if _, err := stmt.Exec(
				c.ComicCount, c.ComicTypeCount, c.NovelCount, c.ShelfCount,
				boolToInt(c.HasActiveSeries), boolToInt(c.HasAnySeriesItem), boolToInt(c.HasAnyEditionItem),
				id,
			); err != nil {
				return err
			}
		}
		return tx.Commit()
	}); err != nil {
		return nil, false, err
	}

	for id, c := range computed {
		if existing, exists := rows[id]; exists {
			c.Enabled = existing.Enabled
		}
		c.Dirty = 0
		rows[id] = c
	}
	return rows, true, nil
}

func computeLibraryCountCacheForIDs(libraryIDs []string) (map[string]libraryCountCacheRow, error) {
	result := make(map[string]libraryCountCacheRow, len(libraryIDs))
	for _, id := range libraryIDs {
		result[id] = libraryCountCacheRow{LibraryID: id}
	}
	if len(libraryIDs) == 0 {
		return result, nil
	}

	// 6 IN clauses per batch; 150*6 = 900 stays safely below even historical 999 SQLite param limits.
	const countCacheBatchSize = 150
	for start := 0; start < len(libraryIDs); start += countCacheBatchSize {
		end := start + countCacheBatchSize
		if end > len(libraryIDs) {
			end = len(libraryIDs)
		}
		batch := libraryIDs[start:end]
		ph := make([]string, len(batch))
		batchArgs := make([]interface{}, len(batch))
		for i, id := range batch {
			ph[i] = "?"
			batchArgs[i] = id
		}
		inClause := strings.Join(ph, ",")

		query := fmt.Sprintf(`WITH counts AS (
			SELECT "libraryId",
			       COUNT(*) AS comicCount,
			       SUM(CASE WHEN "type" = 'comic' THEN 1 ELSE 0 END) AS comicTypeCount,
			       SUM(CASE WHEN "type" = 'novel' THEN 1 ELSE 0 END) AS novelCount
			FROM "Comic"
			WHERE "libraryId" IN (%[1]s)
			GROUP BY "libraryId"
		), valid_series AS (
			SELECT s."id", s."libraryId", COUNT(*) - 1 AS saving
			FROM "ComicSeries" s
			JOIN "Library" l ON l."id" = s."libraryId"
			JOIN "ComicSeriesItem" si ON si."seriesId" = s."id"
			CROSS JOIN "Comic" c ON c."id" = si."comicId" AND c."libraryId" = s."libraryId"
			WHERE %[3]s AND s."libraryId" IN (%[1]s)
			GROUP BY s."id" HAVING COUNT(*) >= %[2]s
		), active_series_flag AS (
			SELECT "libraryId", 1 AS flag FROM valid_series GROUP BY "libraryId"
		), any_series_flag AS (
			SELECT s."libraryId", 1 AS flag
			FROM "ComicSeries" s
			JOIN "ComicSeriesItem" si ON si."seriesId" = s."id"
			WHERE s."libraryId" IN (%[1]s)
			GROUP BY s."libraryId"
		), any_edition_flag AS (
			SELECT c."libraryId", 1 AS flag
			FROM "BookEditionItem" bei
			JOIN "Comic" c ON c."id" = bei."comicId"
			WHERE c."libraryId" IN (%[1]s)
			GROUP BY c."libraryId"
		), edition_grouped AS (
			SELECT c."libraryId", COUNT(DISTINCT bei."comicId") - 1 AS saving
			FROM "BookEditionItem" bei
			JOIN "Comic" c ON c."id" = bei."comicId"
			LEFT JOIN "ComicSeriesItem" si ON si."comicId" = c."id"
			LEFT JOIN valid_series vs ON vs."id" = si."seriesId" AND vs."libraryId" = c."libraryId"
			WHERE vs."id" IS NULL AND c."libraryId" IN (%[1]s)
			GROUP BY c."libraryId", bei."groupId"
			HAVING COUNT(DISTINCT bei."comicId") >= 2
		), combined_savings AS (
			SELECT "libraryId", saving FROM valid_series
			UNION ALL
			SELECT "libraryId", saving FROM edition_grouped
		), savings AS (
			SELECT "libraryId", SUM(saving) AS n FROM combined_savings GROUP BY "libraryId"
		)
		SELECT l."id",
		       COALESCE(l."enabled", 1),
		       COALESCE(cnt.comicCount, 0),
		       COALESCE(cnt.comicTypeCount, 0),
		       COALESCE(cnt.novelCount, 0),
		       COALESCE(cnt.comicCount, 0) - COALESCE(sav.n, 0),
		       COALESCE(asf.flag, 0),
		       COALESCE(ans.flag, 0),
		       COALESCE(ane.flag, 0)
		FROM "Library" l
		LEFT JOIN counts cnt ON cnt."libraryId" = l."id"
		LEFT JOIN savings sav ON sav."libraryId" = l."id"
		LEFT JOIN active_series_flag asf ON asf."libraryId" = l."id"
		LEFT JOIN any_series_flag ans ON ans."libraryId" = l."id"
		LEFT JOIN any_edition_flag ane ON ane."libraryId" = l."id"
		WHERE l."id" IN (%[1]s)`, inClause, effectiveSeriesMinMembersSQL("l"), librarySeriesContentMatchSQL("l", "c"))

		args := make([]interface{}, 0, len(batchArgs)*6)
		for k := 0; k < 6; k++ {
			args = append(args, batchArgs...)
		}

		rows, err := db.Query(query, args...)
		if err != nil {
			return nil, fmt.Errorf("compute library count cache: %w", err)
		}
		for rows.Next() {
			var r libraryCountCacheRow
			var enabledInt, activeSeries, anySeries, anyEdition int
			if err := rows.Scan(
				&r.LibraryID, &enabledInt,
				&r.ComicCount, &r.ComicTypeCount, &r.NovelCount,
				&r.ShelfCount, &activeSeries, &anySeries, &anyEdition,
			); err != nil {
				rows.Close()
				return nil, err
			}
			if r.ShelfCount < 0 {
				r.ShelfCount = 0
			}
			r.Enabled = enabledInt != 0
			r.HasActiveSeries = activeSeries != 0
			r.HasAnySeriesItem = anySeries != 0
			r.HasAnyEditionItem = anyEdition != 0
			result[r.LibraryID] = r
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	return result, nil
}

func isUnfilteredLibraryCountQuery(opts ComicListOptions) bool {
	return strings.TrimSpace(opts.Search) == "" &&
		len(opts.Tags) == 0 &&
		!opts.FavoritesOnly &&
		opts.Category == "" &&
		opts.ReadingStatus == "" &&
		!opts.ExcludeGrouped &&
		(opts.MetaFilter == "" || opts.MetaFilter == "all") &&
		opts.DirectoryPath == "" &&
		!opts.Uncategorized &&
		!opts.Untagged &&
		len(opts.comicIDs) == 0
}

// tryCachedComicListTotal resolves an unfiltered library-scoped total directly from
// LibraryCountCache, avoiding full table scans or double CTE execution on large libraries.
func tryCachedComicListTotal(opts ComicListOptions, logicalShelf bool) (int, bool) {
	if !isUnfilteredLibraryCountQuery(opts) {
		return 0, false
	}
	if len(opts.LibraryIDs) == 0 {
		if opts.FilterLibraryIDs {
			return 0, true
		}
		return 0, false
	}
	// If any raw library ID is empty, unassigned rows might match; defer to SQL.
	for _, raw := range opts.LibraryIDs {
		if strings.TrimSpace(raw) == "" {
			return 0, false
		}
	}
	uniqueIDs := normalizedShelfLibraryIDs(opts.LibraryIDs)
	if len(uniqueIDs) == 0 {
		return 0, false
	}
	if logicalShelf && opts.ContentType != "" {
		return 0, false
	}

	cached, ok, err := ensureLibraryCountCacheFresh(uniqueIDs)
	if err != nil || !ok {
		return 0, false
	}

	total := 0
	for _, id := range uniqueIDs {
		row, exists := cached[id]
		if !exists {
			// Unknown library ID not in Library table: fall back to SQL for exactness.
			return 0, false
		}
		if logicalShelf {
			if !row.Enabled {
				return 0, false
			}
			// Cross-library edition merging can reduce combined shelf count across multiple
			// libraries when any selected library has BookEditionItem rows.
			if len(uniqueIDs) > 1 && row.HasAnyEditionItem {
				return 0, false
			}
			total += row.ShelfCount
		} else {
			switch opts.ContentType {
			case "":
				total += row.ComicCount
			case "novel":
				total += row.NovelCount
			case "comic":
				total += row.ComicTypeCount
			default:
				return 0, false
			}
		}
	}
	return total, true
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
