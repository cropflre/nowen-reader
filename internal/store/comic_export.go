package store

import (
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"
)

// StreamComicsForExport iterates matching comics in deterministic title order using
// keyset cursor batching ((titleSortKey, title, id) > (?, ?, ?)), hydrating tags and
// categories per batch so exporting 100k-1M items keeps memory usage O(batchSize).
func StreamComicsForExport(opts ComicListOptions, batchSize int, fn func(batch []ComicListItem) error) (int, error) {
	if batchSize <= 0 {
		batchSize = 1000
	}
	opts.SeriesView = false
	joinClause, whereClause, joinArgs, filterArgs := comicListFilter(opts)

	hasLast := false
	var lastSortKey, lastTitle, lastID string
	totalEmitted := 0

	for {
		cursorWhere := whereClause
		args := make([]interface{}, 0, len(joinArgs)+len(filterArgs)+4)
		args = append(args, joinArgs...)
		args = append(args, filterArgs...)

		if hasLast {
			cursorCond := `(c."titleSortKey", c."title", c."id") > (?, ?, ?)`
			if cursorWhere == "" {
				cursorWhere = "WHERE " + cursorCond
			} else {
				cursorWhere += " AND " + cursorCond
			}
			args = append(args, lastSortKey, lastTitle, lastID)
		}
		args = append(args, batchSize)

		var query string
		if opts.UserID != "" {
			query = fmt.Sprintf(`
			SELECT c."id", c."filename", c."title", c."titleSortKey", c."pageCount", c."fileSize",
			       c."addedAt", c."updatedAt",
			       COALESCE(ucs."lastReadPage", 0) AS lrp,
			       ucs."lastReadAt" AS lra,
			       COALESCE(ucs."isFavorite", 0) AS isfav,
			       ucs."rating" AS rt,
			       c."sortOrder",
			       COALESCE(ucs."totalReadTime", 0) AS trt,
			       c."author", c."publisher", c."year", c."description",
			       c."language", c."genre", c."metadataSource",
			       COALESCE(ucs."readingStatus", '') AS readingStatus, c."type", COALESCE(c."libraryId", ''), c."coverAspectRatio",
			       c."externalRating", c."externalRatingMax", c."externalRatingSource", c."externalRatingUpdatedAt"
			FROM "Comic" c
			%s %s
			ORDER BY c."titleSortKey" ASC, c."title" ASC, c."id" ASC
			LIMIT ?`, joinClause, cursorWhere)
		} else {
			query = fmt.Sprintf(`
			SELECT c."id", c."filename", c."title", c."titleSortKey", c."pageCount", c."fileSize",
			       c."addedAt", c."updatedAt", c."lastReadPage", c."lastReadAt",
			       c."isFavorite", c."rating", c."sortOrder", c."totalReadTime",
			       c."author", c."publisher", c."year", c."description",
			       c."language", c."genre", c."metadataSource",
			       c."readingStatus", c."type", COALESCE(c."libraryId", ''), c."coverAspectRatio",
			       c."externalRating", c."externalRatingMax", c."externalRatingSource", c."externalRatingUpdatedAt"
			FROM "Comic" c
			%s
			ORDER BY c."titleSortKey" ASC, c."title" ASC, c."id" ASC
			LIMIT ?`, cursorWhere)
		}

		rows, err := db.Query(query, args...)
		if err != nil {
			return totalEmitted, fmt.Errorf("stream comics for export: %w", err)
		}

		batch := make([]ComicListItem, 0, batchSize)
		for rows.Next() {
			var c ComicListItem
			var addedAt, updatedAt time.Time
			var lastReadAtStr sql.NullString
			var lastReadPage, isFavRaw, rating, totalReadTime, year sql.NullInt64
			var extRating, extRatingMax sql.NullFloat64
			var extRatingSource, extRatingUpdatedAtStr sql.NullString

			if err := rows.Scan(
				&c.ID, &c.Filename, &c.Title, &c.TitleSortKey, &c.PageCount, &c.FileSize,
				&addedAt, &updatedAt, &lastReadPage, &lastReadAtStr,
				&isFavRaw, &rating, &c.SortOrder, &totalReadTime,
				&c.Author, &c.Publisher, &year, &c.Description,
				&c.Language, &c.Genre, &c.MetadataSource,
				&c.ReadingStatus, &c.ComicType, &c.LibraryID, &c.CoverAspectRatio,
				&extRating, &extRatingMax, &extRatingSource, &extRatingUpdatedAtStr,
			); err != nil {
				rows.Close()
				return totalEmitted, fmt.Errorf("scan export comic: %w", err)
			}

			c.AddedAt = addedAt.UTC().Format(time.RFC3339Nano)
			c.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
			c.LastReadPage = int(lastReadPage.Int64)
			c.IsFavorite = isFavRaw.Valid && isFavRaw.Int64 != 0
			c.TotalReadTime = int(totalReadTime.Int64)
			c.LastReadAt = formatNullableSQLiteTime(lastReadAtStr)
			if rating.Valid {
				v := int(rating.Int64)
				c.Rating = &v
			}
			if year.Valid {
				v := int(year.Int64)
				c.Year = &v
			}
			if extRating.Valid {
				v := extRating.Float64
				c.ExternalRating = &v
			}
			if extRatingMax.Valid {
				c.ExternalRatingMax = extRatingMax.Float64
			}
			if extRatingSource.Valid {
				c.ExternalRatingSource = extRatingSource.String
			}
			if extRatingUpdatedAtStr.Valid && extRatingUpdatedAtStr.String != "" {
				s := strings.TrimSpace(extRatingUpdatedAtStr.String)
				if parsed := parseSQLiteTime(s); !parsed.IsZero() {
					c.ExternalRatingUpdatedAt = parsed.UTC().Format(time.RFC3339Nano)
				} else {
					c.ExternalRatingUpdatedAt = s
				}
			}
			c.CoverURL = BuildComicCoverURL(c.ID)
			c.Format = strings.ToUpper(ExtractFileFormat(c.Filename))
			c.EditionLabel = ExtractEditionLabel(c.Filename)
			c.Tags = []ComicTagInfo{}
			c.Categories = []ComicCategoryInfo{}

			batch = append(batch, c)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return totalEmitted, err
		}
		rows.Close()

		if len(batch) == 0 {
			break
		}

		last := batch[len(batch)-1]
		lastSortKey, lastTitle, lastID = last.TitleSortKey, last.Title, last.ID
		hasLast = true

		comicIDs := make([]string, len(batch))
		comicIdx := make(map[string]int, len(batch))
		for i, c := range batch {
			comicIDs[i] = c.ID
			comicIdx[c.ID] = i
		}
		if err := loadComicTags(batch, comicIDs, comicIdx); err != nil {
			log.Printf("[Store] Warning: failed to load export tags: %v", err)
		}
		if err := loadComicCategories(batch, comicIDs, comicIdx); err != nil {
			log.Printf("[Store] Warning: failed to load export categories: %v", err)
		}

		if err := fn(batch); err != nil {
			return totalEmitted, err
		}
		totalEmitted += len(batch)

		if len(batch) < batchSize {
			break
		}
	}

	return totalEmitted, nil
}
