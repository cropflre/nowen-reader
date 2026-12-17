package store

import "strings"

func init() {
	Migrations = append(Migrations, Migration{
		Version:     54,
		Description: "Add Library.seriesEnabled for optional directory series in novel libraries",
		SQL: strings.Join([]string{
			`ALTER TABLE "Library" ADD COLUMN "seriesEnabled" BOOLEAN NOT NULL DEFAULT 0;`,
			`UPDATE "Library" SET "seriesEnabled" = 1 WHERE "type" = 'comic';`,
			`DROP TRIGGER IF EXISTS "Library_seriesDepth_insert_check";`,
			`CREATE TRIGGER IF NOT EXISTS "Library_seriesDepth_insert_check" BEFORE INSERT ON "Library" WHEN TYPEOF(NEW."seriesDepth") != 'integer' OR NEW."seriesDepth" < 1 OR NEW."seriesDepth" > 8 OR (NEW."type" = 'novel' AND COALESCE(NEW."seriesEnabled", 0) = 0 AND NEW."seriesDepth" != 1) BEGIN SELECT RAISE(ABORT, 'invalid library seriesDepth'); END;`,
			`DROP TRIGGER IF EXISTS "Library_seriesDepth_update_check";`,
			`CREATE TRIGGER IF NOT EXISTS "Library_seriesDepth_update_check" BEFORE UPDATE OF "type", "seriesEnabled", "seriesDepth" ON "Library" WHEN TYPEOF(NEW."seriesDepth") != 'integer' OR NEW."seriesDepth" < 1 OR NEW."seriesDepth" > 8 OR (NEW."type" = 'novel' AND COALESCE(NEW."seriesEnabled", 0) = 0 AND NEW."seriesDepth" != 1) BEGIN SELECT RAISE(ABORT, 'invalid library seriesDepth'); END;`,
			`DROP TRIGGER IF EXISTS series_source_library_update;`,
			`CREATE TRIGGER series_source_library_update AFTER UPDATE OF "id", "type", "enabled", "seriesEnabled", "seriesDepth", "editionMergeScope" ON "Library" WHEN OLD."id" IS NOT NEW."id" OR OLD."type" IS NOT NEW."type" OR OLD."enabled" IS NOT NEW."enabled" OR OLD."seriesEnabled" IS NOT NEW."seriesEnabled" OR OLD."seriesDepth" IS NOT NEW."seriesDepth" OR OLD."editionMergeScope" IS NOT NEW."editionMergeScope" BEGIN UPDATE "ComicSeriesSourceRevision" SET "revision" = "revision" + 1 WHERE "id" = 1; END;`,
			`DROP TRIGGER IF EXISTS "trg_lcc_library_au";`,
			`CREATE TRIGGER "trg_lcc_library_au" AFTER UPDATE OF "seriesEnabled", "seriesDepth", "type", "enabled" ON "Library" WHEN OLD."seriesEnabled" IS NOT NEW."seriesEnabled" OR OLD."seriesDepth" IS NOT NEW."seriesDepth" OR OLD."type" IS NOT NEW."type" OR OLD."enabled" IS NOT NEW."enabled" BEGIN UPDATE "LibraryCountCache" SET "dirty" = 1 WHERE "libraryId" = NEW."id" AND "dirty" != 1; END;`,
		}, "\n"),
	})
}
