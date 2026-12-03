package store

import "strings"

func init() {
	Migrations = append(Migrations, Migration{
		Version:     51,
		Description: "Add composite covering indexes for large-scale library shelf sorting and joins",
		SQL: strings.Join([]string{
			// Single-library + contentType sorted shelf indexes (match GetAllComics ORDER BY directions)
			`CREATE INDEX IF NOT EXISTS "Comic_lib_type_added_idx" ON "Comic"("libraryId", "type", "addedAt" DESC, "title" DESC, "id" ASC);`,
			`CREATE INDEX IF NOT EXISTS "Comic_lib_type_title_idx" ON "Comic"("libraryId", "type", "titleSortKey", "title", "id");`,
			`CREATE INDEX IF NOT EXISTS "Comic_lib_type_lastread_idx" ON "Comic"("libraryId", "type", "lastReadAt" DESC, "title" DESC, "id" ASC);`,
			// Single-library unfiltered sorted shelf indexes
			`CREATE INDEX IF NOT EXISTS "Comic_lib_added_idx" ON "Comic"("libraryId", "addedAt" DESC, "title" DESC, "id" ASC);`,
			`CREATE INDEX IF NOT EXISTS "Comic_lib_title_idx" ON "Comic"("libraryId", "titleSortKey", "title", "id");`,
			`CREATE INDEX IF NOT EXISTS "Comic_lib_lastread_idx" ON "Comic"("libraryId", "lastReadAt" DESC, "title" DESC, "id" ASC);`,
			// Global home shelf recent sort index
			`CREATE INDEX IF NOT EXISTS "Comic_addedAt_title_id_idx" ON "Comic"("addedAt" DESC, "title" DESC, "id" ASC);`,
			// Covering join indexes for series, edition grouping, and user reading state
			`CREATE INDEX IF NOT EXISTS "ComicSeriesItem_comic_series_idx" ON "ComicSeriesItem"("comicId", "seriesId");`,
			`CREATE INDEX IF NOT EXISTS "BookEditionItem_group_rank_idx" ON "BookEditionItem"("groupId", "formatPriority", "sortIndex", "comicId");`,
			`CREATE INDEX IF NOT EXISTS "UserComicState_user_lastread_idx" ON "UserComicState"("userId", "lastReadAt" DESC, "comicId");`,
		}, "\n"),
	})
}
