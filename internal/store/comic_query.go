package store

import (
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nowen-reader/nowen-reader/internal/model"
)

// ============================================================
// FTS5 trigram + 短词 LIKE 混合全文搜索
// ============================================================

func escapeLikePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// buildComicSearchCondition 将用户输入拆分为多词 AND 条件：
//   - 长度 >= 3 个字符的词走 FTS5 trigram MATCH（支持任意位置中文/英文子串）
//   - 长度 1-2 个字符的短词（trigram 无法索引）回退到转义 LIKE
func buildComicSearchCondition(search string) (string, []interface{}) {
	tokens := strings.Fields(strings.TrimSpace(search))
	if len(tokens) == 0 {
		return "", nil
	}

	var ftsTerms []string
	var clauses []string
	var args []interface{}

	for _, tok := range tokens {
		if utf8.RuneCountInString(tok) >= 3 {
			escaped := strings.ReplaceAll(tok, `"`, `""`)
			ftsTerms = append(ftsTerms, `"`+escaped+`"`)
			continue
		}
		likePattern := "%" + escapeLikePattern(tok) + "%"
		clauses = append(clauses, `(c."title" LIKE ? ESCAPE '\' COLLATE NOCASE OR c."author" LIKE ? ESCAPE '\' COLLATE NOCASE OR c."filename" LIKE ? ESCAPE '\' COLLATE NOCASE OR c."description" LIKE ? ESCAPE '\' COLLATE NOCASE OR c."seriesName" LIKE ? ESCAPE '\' COLLATE NOCASE OR c."genre" LIKE ? ESCAPE '\' COLLATE NOCASE)`)
		args = append(args, likePattern, likePattern, likePattern, likePattern, likePattern, likePattern)
	}

	if len(ftsTerms) > 0 {
		ftsClause := `c.rowid IN (SELECT rowid FROM "ComicFTS" WHERE "ComicFTS" MATCH ?)`
		ftsArg := strings.Join(ftsTerms, " AND ")
		clauses = append([]string{ftsClause}, clauses...)
		args = append([]interface{}{ftsArg}, args...)
	}

	return "(" + strings.Join(clauses, " AND ") + ")", args
}

// ============================================================
// 列表查询类型定义
// ============================================================

// ComicListOptions 保存列表查询参数。
type ComicListOptions struct {
	comicIDs              []string // internal page hydration; never supplied by a client
	Search                string
	Tags                  []string
	FavoritesOnly         bool
	SortBy                string // "title" | "addedAt" | "lastReadAt" | "rating" | "custom"
	SortOrder             string // "asc" | "desc"
	Page                  int
	PageSize              int
	Cursor                string // 可选游标分页令牌（为空时保持原有 page/pageSize 语义）
	Category              string
	ContentType           string   // "comic" | "novel" | "" (全部)
	ReadingStatus         string   // "want" | "reading" | "finished" | "shelved" | "" (全部)
	ExcludeGrouped        bool     // 是否排除已在分组中的漫画（用于分组视图）
	MetaFilter            string   // "all" | "with" | "missing" — 按元数据状态过滤
	UserID                string   // 当前用户ID — 用于按用户取 lastReadAt/lastReadPage/isFavorite
	LibraryIDs            []string // 书库过滤 — 只返回这些书库下的漫画（空=不过滤）
	FilterLibraryIDs      bool     // 如果启用，即使 LibraryIDs 为空也强制过滤（此时返回空）
	DirectoryPath         string   // 单书库目录分类前缀过滤（按路径段边界匹配）
	Uncategorized         bool     // 筛选没有分类关联的作品
	Untagged              bool     // 筛选没有标签关联的作品
	SeriesView            bool     // 是否开启目录折叠混合视图
	MatchSeriesTags       bool     // 折叠查询内部使用：同时匹配目录作品自身标签
	MatchSeriesCategories bool     // 折叠查询内部使用：同时匹配目录作品自身分类
}

// ComicListItem 是漫画在列表结果中的序列化表示。
type ComicListItem struct {
	ID                      string              `json:"id"`
	Filename                string              `json:"filename"`
	Title                   string              `json:"title"`
	TitleSortKey            string              `json:"titleSortKey,omitempty"`
	PageCount               int                 `json:"pageCount"`
	FileSize                int64               `json:"fileSize"`
	AddedAt                 string              `json:"addedAt"`
	UpdatedAt               string              `json:"updatedAt"`
	LastReadPage            int                 `json:"lastReadPage"`
	LastReadPositionRatio   float64             `json:"lastReadPositionRatio"`
	LastReadAt              *string             `json:"lastReadAt"`
	IsFavorite              bool                `json:"isFavorite"`
	Rating                  *int                `json:"rating"`
	SortOrder               int                 `json:"sortOrder"`
	TotalReadTime           int                 `json:"totalReadTime"`
	CoverURL                string              `json:"coverUrl"`
	CoverAspectRatio        float64             `json:"coverAspectRatio"`
	Author                  string              `json:"author"`
	Publisher               string              `json:"publisher"`
	Year                    *int                `json:"year"`
	Description             string              `json:"description"`
	Language                string              `json:"language"`
	Genre                   string              `json:"genre"`
	MetadataSource          string              `json:"metadataSource"`
	CoverImageURL           string              `json:"coverImageUrl,omitempty"`
	ReadingStatus           string              `json:"readingStatus"`
	ComicType               string              `json:"type"`
	LibraryID               string              `json:"libraryId"`
	ExternalRating          *float64            `json:"externalRating"`
	ExternalRatingMax       float64             `json:"externalRatingMax"`
	ExternalRatingSource    string              `json:"externalRatingSource"`
	ExternalRatingUpdatedAt string              `json:"externalRatingUpdatedAt"`
	Tags                    []ComicTagInfo           `json:"tags"`
	Categories              []ComicCategoryInfo      `json:"categories"`
	CanManage               bool                     `json:"canManage,omitempty"`
	CanDownload             bool                     `json:"canDownload,omitempty"`
	ComicCount              int                      `json:"comicCount,omitempty"`
	SeriesID                string                   `json:"seriesId,omitempty"`
	RelativePath            string                   `json:"relativePath,omitempty"`
	Format                  string                   `json:"format,omitempty"`
	EditionLabel            string                   `json:"editionLabel,omitempty"`
	EditionGroupID          string                   `json:"editionGroupId,omitempty"`
	Formats                 []string                 `json:"formats,omitempty"`
	EditionCount            int                      `json:"editionCount,omitempty"`
	PreferredComicID        string                   `json:"preferredComicId,omitempty"`
	FileLocation            *model.ComicFileLocation `json:"fileLocation,omitempty"`
	Editions                []model.ComicEditionInfo `json:"editions,omitempty"`
}

type ComicTagInfo struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type ComicCategoryInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	Icon string `json:"icon"`
}

// ComicListResult 是分页查询的返回结果。
type ComicListResult struct {
	Comics     []ComicListItem `json:"comics"`
	Total      int             `json:"total"`
	Page       int             `json:"page"`
	PageSize   int             `json:"pageSize"`
	TotalPages int             `json:"totalPages"`
	NextCursor string          `json:"nextCursor,omitempty"`
	HasMore    bool            `json:"hasMore,omitempty"`
}

// ============================================================
// 列表查询
// ============================================================

// comicListFilter builds the shared FROM suffix and positional arguments.
func comicListFilter(opts ComicListOptions) (joinClause, whereClause string, joinArgs, args []interface{}) {
	// Shared by physical and logical shelves so filters retain identical semantics.
	var conditions []string
	args = []interface{}{}

	if strings.TrimSpace(opts.Search) != "" {
		if cond, searchArgs := buildComicSearchCondition(opts.Search); cond != "" {
			conditions = append(conditions, cond)
			args = append(args, searchArgs...)
		}
	}

	if opts.FavoritesOnly {
		// 多用户收藏完全按 UserComicState 隔离。
		if opts.UserID != "" {
			conditions = append(conditions, `COALESCE(ucs."isFavorite", 0) = 1`)
		} else {
			conditions = append(conditions, `c."isFavorite" = 1`)
		}
	}

	// Tag filtering: find comics that have ANY of the specified tags
	if len(opts.Tags) > 0 {
		placeholders := make([]string, len(opts.Tags))
		for i, t := range opts.Tags {
			placeholders[i] = "?"
			args = append(args, t)
		}
		tagCondition := fmt.Sprintf(
			`c."id" IN (SELECT ct."comicId" FROM "ComicTag" ct JOIN "Tag" t ON ct."tagId" = t."id" WHERE t."name" IN (%s))`,
			strings.Join(placeholders, ","),
		)
		if opts.MatchSeriesTags {
			tagCondition = "(" + tagCondition + fmt.Sprintf(` OR EXISTS (
				SELECT 1 FROM "ComicSeriesItem" si_tag
				JOIN "ComicSeries" s_tag ON s_tag."id" = si_tag."seriesId" AND s_tag."libraryId" = c."libraryId"
				JOIN "ComicSeriesTag" st_tag ON st_tag."seriesId" = s_tag."id"
				JOIN "Tag" t_tag ON t_tag."id" = st_tag."tagId"
				WHERE si_tag."comicId" = c."id" AND t_tag."name" IN (%s)
			))`, strings.Join(placeholders, ","))
			for _, name := range opts.Tags {
				args = append(args, name)
			}
		}
		conditions = append(conditions, tagCondition)
	}

	// Work categories apply only when querying the collapsed directory shelf.
	if opts.Category != "" && opts.Category != "uncategorized" {
		categoryCondition := `c."id" IN (SELECT cc."comicId" FROM "ComicCategory" cc JOIN "Category" cat ON cc."categoryId" = cat."id" WHERE cat."slug" = ?)`
		args = append(args, opts.Category)
		if opts.MatchSeriesCategories {
			categoryCondition = "(" + categoryCondition + ` OR EXISTS (
				SELECT 1 FROM "ComicSeriesItem" si_cat
				JOIN "ComicSeries" s_cat ON s_cat."id" = si_cat."seriesId" AND s_cat."libraryId" = c."libraryId"
				JOIN "ComicSeriesCategory" sc_cat ON sc_cat."seriesId" = s_cat."id"
				JOIN "Category" cat ON cat."id" = sc_cat."categoryId"
				WHERE si_cat."comicId" = c."id" AND cat."slug" = ?
			))`
			args = append(args, opts.Category)
		}
		conditions = append(conditions, categoryCondition)
	}

	// ContentType filtering: 使用 type 字段高效筛选
	if opts.ContentType == "novel" {
		conditions = append(conditions, `c."type" = 'novel'`)
	} else if opts.ContentType == "comic" {
		conditions = append(conditions, `c."type" = 'comic'`)
	}

	// ReadingStatus filtering: 阅读状态筛选
	// 当 UserID 非空时，按用户级 UserComicState.readingStatus 过滤
	if opts.ReadingStatus != "" {
		if opts.UserID != "" {
			conditions = append(conditions, `ucs."readingStatus" = ?`)
		} else {
			conditions = append(conditions, `c."readingStatus" = ?`)
		}
		args = append(args, opts.ReadingStatus)
	}

	// ExcludeGrouped: 排除已在分组中的漫画（JOIN确保不受孤儿记录影响）
	if opts.ExcludeGrouped {
		conditions = append(conditions, `c."id" NOT IN (SELECT gi."comicId" FROM "ComicGroupItem" gi INNER JOIN "ComicGroup" g ON g."id" = gi."groupId")`)
	}

	// Uncategorized: 筛选没有分类关联的作品
	if opts.Uncategorized || opts.Category == "uncategorized" {
		conditions = append(conditions, `c."id" NOT IN (SELECT "comicId" FROM "ComicCategory")`)
		if opts.MatchSeriesCategories {
			conditions = append(conditions, `NOT EXISTS (
				SELECT 1 FROM "ComicSeriesItem" si_cat
				JOIN "ComicSeries" s_cat ON s_cat."id" = si_cat."seriesId" AND s_cat."libraryId" = c."libraryId"
				JOIN "ComicSeriesCategory" sc_cat ON sc_cat."seriesId" = s_cat."id"
				WHERE si_cat."comicId" = c."id"
			)`)
		}
	}

	// Untagged: 筛选没有标签关联的作品
	if opts.Untagged {
		conditions = append(conditions, `c."id" NOT IN (SELECT "comicId" FROM "ComicTag")`)
		if opts.MatchSeriesTags {
			conditions = append(conditions, `NOT EXISTS (
				SELECT 1 FROM "ComicSeriesItem" si_tag
				JOIN "ComicSeries" s_tag ON s_tag."id" = si_tag."seriesId" AND s_tag."libraryId" = c."libraryId"
				JOIN "ComicSeriesTag" st_tag ON st_tag."seriesId" = s_tag."id"
				WHERE si_tag."comicId" = c."id"
			)`)
		}
	}

	// MetaFilter: 按元数据状态过滤
	if opts.MetaFilter == "with" {
		conditions = append(conditions, `c."metadataSource" != '' AND c."metadataSource" IS NOT NULL`)
	} else if opts.MetaFilter == "missing" {
		conditions = append(conditions, `(c."metadataSource" = '' OR c."metadataSource" IS NULL)`)
	}

	// Library filtering: 只返回用户有权访问的书库下的漫画
	if opts.FilterLibraryIDs {
		if len(opts.LibraryIDs) > 0 {
			placeholders := make([]string, len(opts.LibraryIDs))
			for i, id := range opts.LibraryIDs {
				placeholders[i] = "?"
				args = append(args, id)
			}
			conditions = append(conditions, fmt.Sprintf(`c."libraryId" IN (%s)`, strings.Join(placeholders, ",")))
		} else {
			// 如果启用了过滤但 libraryIds 为空，说明没有任何书库权限，强制返回空结果
			conditions = append(conditions, "1=0")
		}
	} else if len(opts.LibraryIDs) > 0 {
		// 向后兼容（理论上外部调用应该都带 FilterLibraryIDs）
		placeholders := make([]string, len(opts.LibraryIDs))
		for i, id := range opts.LibraryIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		conditions = append(conditions, fmt.Sprintf(`c."libraryId" IN (%s)`, strings.Join(placeholders, ",")))
	}

	if opts.DirectoryPath != "" {
		cleanDir, err := ValidateDirectoryRelativePath(opts.DirectoryPath)
		if err != nil {
			conditions = append(conditions, "1=0")
		} else if cleanDir != "" {
			lower, upper := DirectoryPrefixRange(cleanDir)
			conditions = append(conditions, `c."libraryId" != '' AND c."relativePath" != '' AND c."relativePath" > ? AND c."relativePath" < ?`)
			args = append(args, lower, upper)
		}
	}

	if len(opts.comicIDs) > 0 {
		placeholders := make([]string, len(opts.comicIDs))
		for i, id := range opts.comicIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		conditions = append(conditions, `c."id" IN (`+strings.Join(placeholders, ",")+`)`)
	}

	whereClause = ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	// 当传入 UserID 时，LEFT JOIN UserComicState 以便取该用户的最近阅读/收藏/评分
	joinClause = ""
	joinArgs = []interface{}{}
	if opts.UserID != "" {
		joinClause = `LEFT JOIN "UserComicState" ucs ON ucs."comicId" = c."id" AND ucs."userId" = ?`
		joinArgs = append(joinArgs, opts.UserID)
	}

	return
}

// GetAllComics 根据筛选条件、排序和分页获取漫画列表。
func GetAllComics(opts ComicListOptions) (*ComicListResult, error) {
	if opts.SeriesView {
		return GetAllComicsShelfSafe(opts)
	}
	joinClause, whereClause, joinArgs, args := comicListFilter(opts)

	// Sort — normalize whitespace and unknown values so ORDER BY and cursor encoding always agree.
	opts.SortBy, opts.SortOrder = normalizeComicListSort(opts.SortBy, opts.SortOrder)
	sortField := `c."titleSortKey"`
	switch opts.SortBy {
	case "title":
		sortField = `c."titleSortKey"`
	case "addedAt":
		sortField = "c.\"addedAt\""
	case "updatedAt":
		sortField = "c.\"updatedAt\""
	case "lastReadAt":
		if opts.UserID != "" {
			sortField = `ucs."lastReadAt"`
		} else {
			sortField = "c.\"lastReadAt\""
		}
	case "rating":
		if opts.UserID != "" {
			sortField = `ucs."rating"`
		} else {
			sortField = "c.\"rating\""
		}
	case "custom":
		sortField = "c.\"sortOrder\""
	case "pageCount":
		sortField = `c."pageCount"`
	case "fileSize":
		sortField = "c.\"fileSize\""
	case "metadataSource":
		sortField = "c.\"metadataSource\""
	}
	sortDir := "ASC"
	if opts.SortOrder == "desc" {
		sortDir = "DESC"
	}
	orderClause := fmt.Sprintf(`ORDER BY %s %s, c."title" %s, c."id" ASC`, sortField, sortDir, sortDir)
	if opts.SortBy == "" || opts.SortBy == "title" {
		orderClause = TitleSortOrderSQL("c", sortDir)
	}

	if opts.SortBy == "pageCount" {
		orderClause = fmt.Sprintf(`ORDER BY c."pageCount" %s, c."titleSortKey" ASC, c."id" ASC`, sortDir)
	}

	// Count total (use materialized library count cache when unfiltered; otherwise skip
	// unnecessary LEFT JOIN UserComicState whenever WHERE does not reference ucs.*)
	var total int
	if cachedTotal, ok := tryCachedComicListTotal(opts, false); ok {
		total = cachedTotal
	} else {
		countJoin := joinClause
		countArgs := make([]interface{}, 0, len(joinArgs)+len(args))
		if opts.UserID != "" && !opts.FavoritesOnly && opts.ReadingStatus == "" {
			countJoin = ""
			countArgs = append(countArgs, args...)
		} else {
			countArgs = append(countArgs, joinArgs...)
			countArgs = append(countArgs, args...)
		}
		countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM "Comic" c %s %s`, countJoin, whereClause)
		if err := db.QueryRow(countQuery, countArgs...).Scan(&total); err != nil {
			return nil, fmt.Errorf("count comics: %w", err)
		}
	}

	// Pagination (supports optional O(log N) keyset cursor when opts.Cursor != "")
	page := opts.Page
	pageSize := opts.PageSize
	if page < 1 {
		page = 1
	}

	var decodedCursor *comicListCursor
	if strings.TrimSpace(opts.Cursor) != "" {
		var cErr error
		decodedCursor, cErr = decodeComicCursor(opts.Cursor, opts.SortBy, sortDir)
		if cErr != nil {
			return nil, cErr
		}
	}

	baseOffset := 0
	if decodedCursor != nil {
		if decodedCursor.IsOffset {
			baseOffset = decodedCursor.Offset
		} else if decodedCursor.FallbackOffset > 0 {
			baseOffset = decodedCursor.FallbackOffset
		}
	} else if pageSize > 0 {
		baseOffset = (page - 1) * pageSize
	}

	mainWhere := whereClause
	limitClause := ""
	// 主查询参数顺序：joinArgs(UserID) + args(WHERE) + cursorArgs + LIMIT/OFFSET
	paginationArgs := append(append([]interface{}{}, joinArgs...), args...)
	fetchLimit := 0
	if pageSize > 0 {
		fetchLimit = pageSize + 1 // fetch one extra row to determine HasMore accurately
	}
	if decodedCursor != nil && !decodedCursor.IsOffset {
		cond, cArgs, cErr := buildComicCursorCondition(decodedCursor, opts.SortBy, sortDir, sortField)
		if cErr != nil {
			return nil, cErr
		}
		if cond != "" {
			if mainWhere == "" {
				mainWhere = "WHERE " + cond
			} else {
				mainWhere += " AND " + cond
			}
			paginationArgs = append(paginationArgs, cArgs...)
		}
		if fetchLimit > 0 {
			limitClause = "LIMIT ?"
			paginationArgs = append(paginationArgs, fetchLimit)
		}
	} else if fetchLimit > 0 {
		offset := (page - 1) * pageSize
		if decodedCursor != nil && decodedCursor.IsOffset {
			offset = decodedCursor.Offset
		}
		limitClause = "LIMIT ? OFFSET ?"
		paginationArgs = append(paginationArgs, fetchLimit, offset)
	} else if decodedCursor != nil && decodedCursor.IsOffset && decodedCursor.Offset > 0 {
		limitClause = "LIMIT -1 OFFSET ?"
		paginationArgs = append(paginationArgs, decodedCursor.Offset)
	}

	totalPages := 1
	if pageSize > 0 && total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	if pageSize <= 0 {
		pageSize = total
	}

	// Main query — 带 UserID 时个人状态完全来自 UserComicState。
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
		       c."externalRating", c."externalRatingMax", c."externalRatingSource", c."externalRatingUpdatedAt",
		       CAST(c."addedAt" AS TEXT), CAST(c."updatedAt" AS TEXT), CAST(ucs."lastReadAt" AS TEXT)
		FROM "Comic" c
		%s %s %s %s
	`, joinClause, mainWhere, orderClause, limitClause)
	} else {
		query = fmt.Sprintf(`
		SELECT c."id", c."filename", c."title", c."titleSortKey", c."pageCount", c."fileSize",
		       c."addedAt", c."updatedAt", c."lastReadPage", c."lastReadAt",
		       c."isFavorite", c."rating", c."sortOrder", c."totalReadTime",
		       c."author", c."publisher", c."year", c."description",
		       c."language", c."genre", c."metadataSource",
		       c."readingStatus", c."type", COALESCE(c."libraryId", ''), c."coverAspectRatio",
		       c."externalRating", c."externalRatingMax", c."externalRatingSource", c."externalRatingUpdatedAt",
		       CAST(c."addedAt" AS TEXT), CAST(c."updatedAt" AS TEXT), CAST(c."lastReadAt" AS TEXT)
		FROM "Comic" c
		%s %s %s
	`, mainWhere, orderClause, limitClause)
	}

	rows, err := db.Query(query, paginationArgs...)
	if err != nil {
		return nil, fmt.Errorf("query comics: %w", err)
	}
	defer rows.Close()

	type rowCursorMeta struct {
		rawAddedAt    string
		rawUpdatedAt  string
		rawLastReadAt string
		hasLastReadAt bool
	}

	var comics []ComicListItem
	var cursorMetas []rowCursorMeta
	for rows.Next() {
		var c ComicListItem
		var addedAt, updatedAt time.Time
		// 注意：当带 UserID 时，lastReadAt/lastReadPage/isFavorite/rating/totalReadTime
		// 经过 COALESCE 后 SQLite 驱动会返回 TEXT/INT，与原列的 *time.Time 不兼容，
		// 因此这里统一用 NullString/NullInt64 接收，再做转换。
		var lastReadAtStr sql.NullString
		var lastReadPage sql.NullInt64
		var isFavRaw sql.NullInt64
		var rating sql.NullInt64
		var totalReadTime sql.NullInt64
		var year sql.NullInt64
		var extRating sql.NullFloat64
		var extRatingMax sql.NullFloat64
		var extRatingSource sql.NullString
		var extRatingUpdatedAtStr sql.NullString
		var rawAddedAtStr, rawUpdatedAtStr, rawLastReadAtStr sql.NullString

		if err := rows.Scan(
			&c.ID, &c.Filename, &c.Title, &c.TitleSortKey, &c.PageCount, &c.FileSize,
			&addedAt, &updatedAt, &lastReadPage, &lastReadAtStr,
			&isFavRaw, &rating, &c.SortOrder, &totalReadTime,
			&c.Author, &c.Publisher, &year, &c.Description,
			&c.Language, &c.Genre, &c.MetadataSource,
			&c.ReadingStatus, &c.ComicType, &c.LibraryID, &c.CoverAspectRatio,
			&extRating, &extRatingMax, &extRatingSource, &extRatingUpdatedAtStr,
			&rawAddedAtStr, &rawUpdatedAtStr, &rawLastReadAtStr,
		); err != nil {
			return nil, fmt.Errorf("scan comic: %w", err)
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
			parsed := parseSQLiteTime(s)
			if !parsed.IsZero() {
				c.ExternalRatingUpdatedAt = parsed.UTC().Format(time.RFC3339Nano)
			} else {
				c.ExternalRatingUpdatedAt = s
			}
		}
		c.CoverURL = BuildComicCoverURL(c.ID)
		c.Format = strings.ToUpper(ExtractFileFormat(c.Filename))
		c.EditionLabel = ExtractEditionLabel(c.Filename)

		// Initialize empty slices (not null in JSON)
		c.Tags = []ComicTagInfo{}
		c.Categories = []ComicCategoryInfo{}

		comics = append(comics, c)
		cursorMetas = append(cursorMetas, rowCursorMeta{
			rawAddedAt:    rawAddedAtStr.String,
			rawUpdatedAt:  rawUpdatedAtStr.String,
			rawLastReadAt: rawLastReadAtStr.String,
			hasLastReadAt: rawLastReadAtStr.Valid,
		})
	}

	hasMore := false
	nextCursor := ""
	if opts.PageSize > 0 && len(comics) > opts.PageSize {
		hasMore = true
		comics = comics[:opts.PageSize]
		cursorMetas = cursorMetas[:opts.PageSize]
		lastIdx := len(comics) - 1
		meta := cursorMetas[lastIdx]
		nextCursor = buildKeysetCursorFromRow(opts.SortBy, sortDir, comics[lastIdx], meta.rawAddedAt, meta.rawUpdatedAt, meta.rawLastReadAt, meta.hasLastReadAt, baseOffset+len(comics))
	}

	if comics == nil {
		comics = []ComicListItem{}
	}

	// Batch load tags and categories for all comics
	if len(comics) > 0 {
		comicIDs := make([]string, len(comics))
		comicIdx := make(map[string]int, len(comics))
		for i, c := range comics {
			comicIDs[i] = c.ID
			comicIdx[c.ID] = i
		}

		// Load tags
		if err := loadComicTags(comics, comicIDs, comicIdx); err != nil {
			log.Printf("[Store] Warning: failed to load tags: %v", err)
		}

		// Load categories
		if err := loadComicCategories(comics, comicIDs, comicIdx); err != nil {
			log.Printf("[Store] Warning: failed to load categories: %v", err)
		}

		// Hydrate multi-format edition badges when querying flat shelves with accessible scope
		if len(opts.comicIDs) == 0 {
			_ = hydrateComicEditionSummaries(comics, opts)
		}
	}

	return &ComicListResult{
		Comics:     comics,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// batchSize 是 IN 查询的最大参数数量，避免超出 SQLite SQLITE_MAX_VARIABLE_NUMBER 限制。
const batchSize = 500

// loadComicTags 批量加载一组漫画的标签（自动分批，避免 IN 参数超限）。
func loadComicTags(comics []ComicListItem, ids []string, idx map[string]int) error {
	if len(ids) == 0 {
		return nil
	}
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		placeholders := make([]string, len(batch))
		args := make([]interface{}, len(batch))
		for i, id := range batch {
			placeholders[i] = "?"
			args[i] = id
		}
		query := fmt.Sprintf(`
			SELECT ct."comicId", t."name", t."color"
			FROM "ComicTag" ct
			JOIN "Tag" t ON ct."tagId" = t."id"
			WHERE ct."comicId" IN (%s)
		`, strings.Join(placeholders, ","))

		rows, err := db.Query(query, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var comicID, name, color string
			if err := rows.Scan(&comicID, &name, &color); err != nil {
				continue
			}
			if i, ok := idx[comicID]; ok {
				comics[i].Tags = append(comics[i].Tags, ComicTagInfo{Name: name, Color: color})
			}
		}
		rows.Close()
	}
	return nil
}

// loadComicCategories 批量加载一组漫画的分类（自动分批）。
func loadComicCategories(comics []ComicListItem, ids []string, idx map[string]int) error {
	if len(ids) == 0 {
		return nil
	}
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		placeholders := make([]string, len(batch))
		args := make([]interface{}, len(batch))
		for i, id := range batch {
			placeholders[i] = "?"
			args[i] = id
		}
		query := fmt.Sprintf(`
			SELECT cc."comicId", cat."id", cat."name", cat."slug", cat."icon"
			FROM "ComicCategory" cc
			JOIN "Category" cat ON cc."categoryId" = cat."id"
			WHERE cc."comicId" IN (%s)
		`, strings.Join(placeholders, ","))

		rows, err := db.Query(query, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var comicID string
			var ci ComicCategoryInfo
			if err := rows.Scan(&comicID, &ci.ID, &ci.Name, &ci.Slug, &ci.Icon); err != nil {
				continue
			}
			if i, ok := idx[comicID]; ok {
				comics[i].Categories = append(comics[i].Categories, ci)
			}
		}
		rows.Close()
	}
	return nil
}

// GetComicByID 根据ID获取单个漫画（含标签和分类）。
func GetComicByID(id string) (*ComicListItem, error) {
	query := `
		SELECT c."id", c."filename", COALESCE(NULLIF(c."relativePath", ''), c."filename"), c."title", c."pageCount", c."fileSize",
		       c."addedAt", c."updatedAt", c."lastReadPage", c."lastReadAt",
		       c."isFavorite", c."rating", c."sortOrder", c."totalReadTime",
		       c."author", c."publisher", c."year", c."description",
		       c."language", c."genre", c."metadataSource",
		       c."readingStatus", c."type", COALESCE(c."libraryId", ''), c."coverImageUrl", c."coverAspectRatio",
		       c."externalRating", c."externalRatingMax", c."externalRatingSource", c."externalRatingUpdatedAt",
		       COALESCE(c."format", ''), COALESCE(c."editionLabel", '')
		FROM "Comic" c WHERE c."id" = ?
	`
	var c ComicListItem
	var addedAt, updatedAt time.Time
	var lastReadAt sql.NullTime
	var rating sql.NullInt64
	var year sql.NullInt64
	var isFav int
	var extRating sql.NullFloat64
	var extRatingMax sql.NullFloat64
	var extRatingSource sql.NullString
	var extRatingUpdatedAtStr sql.NullString

	err := db.QueryRow(query, id).Scan(
		&c.ID, &c.Filename, &c.RelativePath, &c.Title, &c.PageCount, &c.FileSize,
		&addedAt, &updatedAt, &c.LastReadPage, &lastReadAt,
		&isFav, &rating, &c.SortOrder, &c.TotalReadTime,
		&c.Author, &c.Publisher, &year, &c.Description,
		&c.Language, &c.Genre, &c.MetadataSource,
		&c.ReadingStatus, &c.ComicType, &c.LibraryID, &c.CoverImageURL, &c.CoverAspectRatio,
		&extRating, &extRatingMax, &extRatingSource, &extRatingUpdatedAtStr,
		&c.Format, &c.EditionLabel,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if c.Format == "" {
		c.Format = ExtractFileFormat(c.RelativePath)
	}
	c.Format = strings.ToUpper(c.Format)
	if c.EditionLabel == "" {
		c.EditionLabel = ExtractEditionLabel(c.RelativePath)
	}

	c.AddedAt = addedAt.UTC().Format(time.RFC3339Nano)
	c.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
	c.IsFavorite = isFav != 0
	if lastReadAt.Valid {
		s := lastReadAt.Time.UTC().Format(time.RFC3339Nano)
		c.LastReadAt = &s
	}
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
		parsed := parseSQLiteTime(s)
		if !parsed.IsZero() {
			c.ExternalRatingUpdatedAt = parsed.UTC().Format(time.RFC3339Nano)
		} else {
			c.ExternalRatingUpdatedAt = s
		}
	}
	c.CoverURL = BuildComicCoverURL(c.ID)

	// Tags
	c.Tags = []ComicTagInfo{}
	tagRows, err := db.Query(`
		SELECT t."name", t."color"
		FROM "ComicTag" ct JOIN "Tag" t ON ct."tagId" = t."id"
		WHERE ct."comicId" = ?
	`, id)
	if err == nil {
		defer tagRows.Close()
		for tagRows.Next() {
			var ti ComicTagInfo
			if tagRows.Scan(&ti.Name, &ti.Color) == nil {
				c.Tags = append(c.Tags, ti)
			}
		}
	}

	// Categories
	c.Categories = []ComicCategoryInfo{}
	catRows, err := db.Query(`
		SELECT cat."id", cat."name", cat."slug", cat."icon"
		FROM "ComicCategory" cc JOIN "Category" cat ON cc."categoryId" = cat."id"
		WHERE cc."comicId" = ?
	`, id)
	if err == nil {
		defer catRows.Close()
		for catRows.Next() {
			var ci ComicCategoryInfo
			if catRows.Scan(&ci.ID, &ci.Name, &ci.Slug, &ci.Icon) == nil {
				c.Categories = append(c.Categories, ci)
			}
		}
	}

	return &c, nil
}

// GetComicByIDForUser 根据ID获取单个漫画及当前用户的独立状态。
func GetComicByIDForUser(comicID string, userID string) (*ComicListItem, error) {
	query := `
		SELECT c."id", c."filename", COALESCE(NULLIF(c."relativePath", ''), c."filename"), c."title", c."pageCount", c."fileSize",
		       c."addedAt", c."updatedAt",
		       COALESCE(ucs."lastReadPage", 0) AS lrp,
		       COALESCE(ucs."lastReadPositionRatio", 0) AS lrr,
		       ucs."lastReadAt" AS lra,
		       COALESCE(ucs."isFavorite", 0) AS isfav,
		       ucs."rating" AS rt,
		       c."sortOrder",
		       COALESCE(ucs."totalReadTime", 0) AS trt,
		       c."author", c."publisher", c."year", c."description",
		       c."language", c."genre", c."metadataSource",
		       COALESCE(ucs."readingStatus", '') AS readingStatus,
		       c."type", COALESCE(c."libraryId", ''), c."coverAspectRatio",
		       c."externalRating", c."externalRatingMax", c."externalRatingSource", c."externalRatingUpdatedAt",
		       COALESCE(c."format", ''), COALESCE(c."editionLabel", '')
		FROM "Comic" c
		LEFT JOIN "UserComicState" ucs ON ucs."comicId" = c."id" AND ucs."userId" = ?
		WHERE c."id" = ?
	`
	var ci ComicListItem
	var addedAt, updatedAt time.Time
	var lastReadAtStr sql.NullString
	var lastReadPage sql.NullInt64
	var lastReadPositionRatio sql.NullFloat64
	var isFavRaw sql.NullInt64
	var rating sql.NullInt64
	var totalReadTime sql.NullInt64
	var year sql.NullInt64
	var extRating sql.NullFloat64
	var extRatingMax sql.NullFloat64
	var extRatingSource sql.NullString
	var extRatingUpdatedAtStr sql.NullString

	err := db.QueryRow(query, userID, comicID).Scan(
		&ci.ID, &ci.Filename, &ci.RelativePath, &ci.Title, &ci.PageCount, &ci.FileSize,
		&addedAt, &updatedAt, &lastReadPage, &lastReadPositionRatio, &lastReadAtStr,
		&isFavRaw, &rating, &ci.SortOrder, &totalReadTime,
		&ci.Author, &ci.Publisher, &year, &ci.Description,
		&ci.Language, &ci.Genre, &ci.MetadataSource,
		&ci.ReadingStatus, &ci.ComicType, &ci.LibraryID, &ci.CoverAspectRatio,
		&extRating, &extRatingMax, &extRatingSource, &extRatingUpdatedAtStr,
		&ci.Format, &ci.EditionLabel,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if ci.Format == "" {
		ci.Format = ExtractFileFormat(ci.RelativePath)
	}
	ci.Format = strings.ToUpper(ci.Format)
	if ci.EditionLabel == "" {
		ci.EditionLabel = ExtractEditionLabel(ci.RelativePath)
	}

	ci.AddedAt = addedAt.UTC().Format(time.RFC3339Nano)
	ci.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
	ci.IsFavorite = isFavRaw.Int64 != 0
	ci.LastReadAt = formatNullableSQLiteTime(lastReadAtStr)
	if lastReadPage.Valid {
		ci.LastReadPage = int(lastReadPage.Int64)
	}
	if lastReadPositionRatio.Valid {
		ratio := lastReadPositionRatio.Float64
		if ratio < 0 {
			ratio = 0
		} else if ratio > 1 {
			ratio = 1
		}
		ci.LastReadPositionRatio = ratio
	}
	if rating.Valid {
		v := int(rating.Int64)
		ci.Rating = &v
	}
	if year.Valid {
		v := int(year.Int64)
		ci.Year = &v
	}
	if extRating.Valid {
		v := extRating.Float64
		ci.ExternalRating = &v
	}
	if extRatingMax.Valid {
		ci.ExternalRatingMax = extRatingMax.Float64
	}
	if extRatingSource.Valid {
		ci.ExternalRatingSource = extRatingSource.String
	}
	if extRatingUpdatedAtStr.Valid && extRatingUpdatedAtStr.String != "" {
		s := strings.TrimSpace(extRatingUpdatedAtStr.String)
		parsed := parseSQLiteTime(s)
		if !parsed.IsZero() {
			ci.ExternalRatingUpdatedAt = parsed.UTC().Format(time.RFC3339Nano)
		} else {
			ci.ExternalRatingUpdatedAt = s
		}
	}
	if totalReadTime.Valid {
		ci.TotalReadTime = int(totalReadTime.Int64)
	}
	ci.CoverURL = BuildComicCoverURL(ci.ID)

	// Tags
	ci.Tags = []ComicTagInfo{}
	tagRows, err := db.Query(`
		SELECT t."name", t."color"
		FROM "ComicTag" ct JOIN "Tag" t ON ct."tagId" = t."id"
		WHERE ct."comicId" = ?
	`, comicID)
	if err == nil {
		defer tagRows.Close()
		for tagRows.Next() {
			var ti ComicTagInfo
			if tagRows.Scan(&ti.Name, &ti.Color) == nil {
				ci.Tags = append(ci.Tags, ti)
			}
		}
	}

	// Categories
	ci.Categories = []ComicCategoryInfo{}
	catRows, err := db.Query(`
		SELECT cat."id", cat."name", cat."slug", cat."icon"
		FROM "ComicCategory" cc JOIN "Category" cat ON cc."categoryId" = cat."id"
		WHERE cc."comicId" = ?
	`, comicID)
	if err == nil {
		defer catRows.Close()
		for catRows.Next() {
			var ci2 ComicCategoryInfo
			if catRows.Scan(&ci2.ID, &ci2.Name, &ci2.Slug, &ci2.Icon) == nil {
				ci.Categories = append(ci.Categories, ci2)
			}
		}
	}

	return &ci, nil
}

// ============================================================
// 推荐系统查询
// ============================================================

// RecommendationComic 保存推荐所需的漫画数据。
type RecommendationComic struct {
	ID            string
	Title         string
	Author        string
	Genre         string
	Filename      string
	Type          string
	PageCount     int
	LastReadPage  int
	LastReadAt    *time.Time
	IsFavorite    bool
	Rating        *int
	TotalReadTime int
	Tags          []ComicTagInfo
	Categories    []ComicCategoryInfo
}

// GetAllComicsForRecommendation 返回所有漫画的推荐所需数据（分批加载标签/分类，避免 IN 参数超限）。
func GetAllComicsForRecommendation(filterLibraryIDs bool, libraryIDs ...string) ([]RecommendationComic, error) {
	if filterLibraryIDs && len(libraryIDs) == 0 {
		return []RecommendationComic{}, nil
	}
	var args []interface{}
	for _, id := range libraryIDs {
		args = append(args, id)
	}
	rows, err := db.Query(`
		SELECT "id", "title", "author", "genre",
		       "filename", "type", "pageCount", "lastReadPage", "lastReadAt", "isFavorite",
		       "rating", "totalReadTime"
		FROM "Comic"
	`+func() string {
		if len(libraryIDs) == 0 {
			return ""
		}
		ph := make([]string, len(libraryIDs))
		for i := range libraryIDs {
			ph[i] = "?"
		}
		return fmt.Sprintf(` WHERE "libraryId" IN (%s)`, strings.Join(ph, ","))
	}()+`
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var comics []RecommendationComic
	for rows.Next() {
		var c RecommendationComic
		var lastReadAt sql.NullTime
		var rating sql.NullInt64
		var isFav int

		if err := rows.Scan(
			&c.ID, &c.Title, &c.Author, &c.Genre,
			&c.Filename, &c.Type, &c.PageCount, &c.LastReadPage, &lastReadAt, &isFav,
			&rating, &c.TotalReadTime,
		); err != nil {
			continue
		}
		c.IsFavorite = isFav != 0
		if lastReadAt.Valid {
			c.LastReadAt = &lastReadAt.Time
		}
		if rating.Valid {
			v := int(rating.Int64)
			c.Rating = &v
		}
		c.Tags = []ComicTagInfo{}
		c.Categories = []ComicCategoryInfo{}
		comics = append(comics, c)
	}

	if len(comics) == 0 {
		return comics, nil
	}

	// 构建 ID 索引
	ids := make([]string, len(comics))
	idx := make(map[string]int, len(comics))
	for i, c := range comics {
		ids[i] = c.ID
		idx[c.ID] = i
	}

	// 分批加载标签
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		ph := make([]string, len(batch))
		args := make([]interface{}, len(batch))
		for i, id := range batch {
			ph[i] = "?"
			args[i] = id
		}
		tagQuery := fmt.Sprintf(`
			SELECT ct."comicId", t."name", t."color"
			FROM "ComicTag" ct JOIN "Tag" t ON ct."tagId" = t."id"
			WHERE ct."comicId" IN (%s)
		`, strings.Join(ph, ","))
		tagRows, err := db.Query(tagQuery, args...)
		if err == nil {
			for tagRows.Next() {
				var comicID, name, color string
				if tagRows.Scan(&comicID, &name, &color) == nil {
					if i, ok := idx[comicID]; ok {
						comics[i].Tags = append(comics[i].Tags, ComicTagInfo{Name: name, Color: color})
					}
				}
			}
			tagRows.Close()
		}
	}

	// 分批加载分类
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		ph := make([]string, len(batch))
		args := make([]interface{}, len(batch))
		for i, id := range batch {
			ph[i] = "?"
			args[i] = id
		}
		catQuery := fmt.Sprintf(`
			SELECT cc."comicId", cat."id", cat."name", cat."slug", cat."icon"
			FROM "ComicCategory" cc JOIN "Category" cat ON cc."categoryId" = cat."id"
			WHERE cc."comicId" IN (%s)
		`, strings.Join(ph, ","))
		catRows, err := db.Query(catQuery, args...)
		if err == nil {
			for catRows.Next() {
				var comicID string
				var ci ComicCategoryInfo
				if catRows.Scan(&comicID, &ci.ID, &ci.Name, &ci.Slug, &ci.Icon) == nil {
					if i, ok := idx[comicID]; ok {
						comics[i].Categories = append(comics[i].Categories, ci)
					}
				}
			}
			catRows.Close()
		}
	}

	return comics, nil
}

// ============================================================
// OPDS 查询
// ============================================================

// OPDSComicRow 用于 OPDS 查询。
type OPDSComicRow struct {
	ID                    string
	Title                 string
	Author                string
	Description           string
	Language              string
	Genre                 string
	Publisher             string
	Year                  int
	PageCount             int
	FileSize              int64
	AddedAt               string
	UpdatedAt             string
	Tags                  []string
	Filename              string
	ComicType             string
	SeriesID              string
	SeriesTitle           string
	SectionTitle          string
	DisplayLabel          string
	CollectionSeriesTitle string
	CollectionRefs        []OPDSCollectionRef
	Editions              []OPDSEditionRow
	LastReadPage          int
	LastReadAt            string
}

// OPDSEditionRow identifies one downloadable edition variant for an OPDS entry.
type OPDSEditionRow struct {
	ComicID  string
	Filename string
	Format   string
	FileSize int64
}

// OPDSCollectionRef identifies a curated collection containing a publication.
type OPDSCollectionRef struct {
	ID    int
	Title string
}

// OPDSSeriesRow is a series from a comic library exposed by the OPDS catalog.
type OPDSSeriesRow struct {
	ID           string
	Title        string
	CoverComicID string
	CoverURL     string
	ItemCount    int
	UpdatedAt    string
}

// OPDSCollectionRow is an administrator-curated comic collection exposed by
// the OPDS catalog after member-level download filtering.
type OPDSCollectionRow struct {
	ID           int
	Title        string
	CoverURL     string
	CoverComicID string
	ItemCount    int
	UpdatedAt    string
}

type OPDSSort string

const (
	OPDSSortTitle  OPDSSort = "title"
	OPDSSortRecent OPDSSort = "recent"
)

// OPDSQueryOptions is deliberately narrower than the general comic query.
// OPDS is an acquisition catalog, so callers must provide the current user's
// downloadable library IDs.
type OPDSQueryOptions struct {
	LibraryIDs    []string
	UserID        string
	Search        string
	SeriesID      string
	CollectionID  int
	FavoritesOnly bool
	Sort          OPDSSort
	Limit         int
	Offset        int
}

type OPDSSeriesQueryOptions struct {
	LibraryIDs []string
	SeriesID   string
	Limit      int
	Offset     int
}

type OPDSCollectionQueryOptions struct {
	LibraryIDs   []string
	CollectionID int
	Limit        int
	Offset       int
}

func opdsPublicationFormatCondition(alias string) string {
	filename := alias + `."filename"`
	return fmt.Sprintf(`(
		LOWER(%[1]s) LIKE '%%.cbz'
		OR LOWER(%[1]s) LIKE '%%.zip'
		OR LOWER(%[1]s) LIKE '%%.cbr'
		OR LOWER(%[1]s) LIKE '%%.rar'
		OR LOWER(%[1]s) LIKE '%%.cb7'
		OR LOWER(%[1]s) LIKE '%%.7z'
		OR LOWER(%[1]s) LIKE '%%.pdf'
		OR LOWER(%[1]s) LIKE '%%.epub'
		OR LOWER(%[1]s) LIKE '%%.mobi'
		OR LOWER(%[1]s) LIKE '%%.azw3'
		OR LOWER(%[1]s) LIKE '%%.txt'
		OR LOWER(%[1]s) LIKE '%%.html'
		OR LOWER(%[1]s) LIKE '%%.htm'
	)`, filename)
}

const opdsCollectionMembersCTE = `WITH "OPDSCollectionExpanded" AS (
	SELECT gi."groupId", gi."comicId", 1 AS "sourceOrder", gi."sortIndex" AS "outerSort",
	       -1 AS "sectionSort", 0 AS "innerSort", '' AS "seriesTitle"
	FROM "ComicGroupItem" gi
	UNION ALL
	SELECT cgs."groupId", csi."comicId", 0 AS "sourceOrder", cgs."sortIndex" AS "outerSort",
	       COALESCE(css."sortIndex", -1) AS "sectionSort", csi."sortIndex" AS "innerSort",
	       cs."title" AS "seriesTitle"
	FROM "ComicGroupSeries" cgs
	JOIN "ComicSeries" cs ON cs."id" = cgs."seriesId"
	JOIN "ComicSeriesItem" csi ON csi."seriesId" = cs."id"
	JOIN "Comic" c_series ON c_series."id" = csi."comicId" AND c_series."libraryId" = cs."libraryId"
	LEFT JOIN "ComicSeriesSection" css ON css."id" = csi."sectionId" AND css."seriesId" = cs."id"
), "OPDSCollectionMember" AS (
	SELECT expanded.*,
	       ROW_NUMBER() OVER (
	           PARTITION BY expanded."groupId", expanded."comicId"
	           ORDER BY expanded."sourceOrder", expanded."outerSort", expanded."sectionSort",
	                    expanded."innerSort", expanded."comicId"
	       ) AS "membershipRank"
	FROM "OPDSCollectionExpanded" expanded
) `

// GetOPDSComics returns supported publications from enabled comic libraries.
// Library type is the content boundary; novel libraries are excluded even when
// they contain a file format also used by comic libraries.
func GetOPDSComics(opts OPDSQueryOptions) ([]OPDSComicRow, int, error) {
	conditions := []string{
		`l."type" = 'comic'`,
		`l."enabled" = 1`,
		opdsPublicationFormatCondition("c"),
	}
	args := make([]interface{}, 0, len(opts.LibraryIDs)+5)
	args = append(args, opts.UserID)
	queryPrefix := ""
	collectionJoin := ""
	collectionSeriesTitle := `''`
	if opts.CollectionID > 0 {
		queryPrefix = opdsCollectionMembersCTE
		collectionJoin = `
		JOIN "OPDSCollectionMember" opds_collection_member
			ON opds_collection_member."comicId" = c."id"
			AND opds_collection_member."groupId" = ?
			AND opds_collection_member."membershipRank" = 1`
		collectionSeriesTitle = `opds_collection_member."seriesTitle"`
		args = append(args, opts.CollectionID)
	}

	if len(opts.LibraryIDs) == 0 {
		conditions = append(conditions, `1 = 0`)
	} else {
		placeholders := make([]string, len(opts.LibraryIDs))
		for i, id := range opts.LibraryIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		conditions = append(conditions, fmt.Sprintf(`c."libraryId" IN (%s)`, strings.Join(placeholders, ",")))
	}

	if opts.FavoritesOnly {
		conditions = append(conditions, `EXISTS (
			SELECT 1 FROM "UserComicState" ucs
			WHERE ucs."comicId" = c."id" AND ucs."userId" = ? AND ucs."isFavorite" = 1
		)`)
		args = append(args, opts.UserID)
	}
	if opts.SeriesID != "" {
		conditions = append(conditions, `csi."seriesId" = ?`, `cs."libraryId" = c."libraryId"`)
		args = append(args, opts.SeriesID)
	}
	if search := strings.TrimSpace(opts.Search); search != "" {
		conditions = append(conditions, `(c."title" LIKE ? OR c."author" LIKE ?)`)
		pattern := "%" + search + "%"
		args = append(args, pattern, pattern)
	}

	fromWhere := `
		FROM "Comic" c
		JOIN "Library" l ON l."id" = c."libraryId"
		LEFT JOIN "UserComicState" opds_ucs
			ON opds_ucs."comicId" = c."id" AND opds_ucs."userId" = ?
		` + collectionJoin + `
		LEFT JOIN "ComicSeriesItem" csi ON csi."comicId" = c."id"
		LEFT JOIN (
			SELECT csi2."seriesId"
			FROM "ComicSeriesItem" csi2
			JOIN "ComicSeries" cs2 ON cs2."id" = csi2."seriesId"
			JOIN "Library" l2 ON l2."id" = cs2."libraryId"
			JOIN "Comic" c2 ON c2."id" = csi2."comicId" AND c2."libraryId" = cs2."libraryId"
			WHERE ` + opdsPublicationFormatCondition("c2") + `
			GROUP BY csi2."seriesId"
			HAVING COUNT(DISTINCT c2."id") >= ` + effectiveSeriesMinMembersSQL("l2") + `
		) publishable_series ON publishable_series."seriesId" = csi."seriesId"
		LEFT JOIN "ComicSeries" cs ON cs."id" = publishable_series."seriesId" AND cs."libraryId" = c."libraryId"
		LEFT JOIN "ComicSeriesSection" css ON css."id" = csi."sectionId" AND css."seriesId" = cs."id"
		WHERE ` + strings.Join(conditions, " AND ")
	var total int
	if err := db.QueryRow(queryPrefix+`SELECT COUNT(*) `+fromWhere, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	orderBy := TitleSortOrderSQL("c", "ASC")
	if opts.CollectionID > 0 {
		orderBy = `ORDER BY opds_collection_member."sourceOrder", opds_collection_member."outerSort",
			opds_collection_member."sectionSort", opds_collection_member."innerSort", c."id"`
	} else if opts.Sort == OPDSSortRecent {
		orderBy = `ORDER BY c."addedAt" DESC, c."id" ASC`
	} else if opts.SeriesID != "" {
		orderBy = `ORDER BY COALESCE(css."sortIndex", -1), csi."sortIndex", c."id"`
	}
	query := queryPrefix + fmt.Sprintf(`
		SELECT c."id", c."title", c."author", c."description", c."language",
		       c."genre", c."publisher", c."year", c."pageCount", c."fileSize",
		       c."addedAt", c."updatedAt", c."filename", c."type",
		       COALESCE(cs."id", ''), COALESCE(cs."title", ''),
		       COALESCE(css."title", ''), COALESCE(csi."displayLabel", ''),
		       COALESCE(%s, ''),
		       COALESCE(opds_ucs."lastReadPage", 0), opds_ucs."lastReadAt"
		%s %s
	`, collectionSeriesTitle, fromWhere, orderBy)
	if opts.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", opts.Limit)
		if opts.Offset > 0 {
			query += fmt.Sprintf(" OFFSET %d", opts.Offset)
		}
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var comics []OPDSComicRow
	for rows.Next() {
		var c OPDSComicRow
		var addedAt, updatedAt time.Time
		var year sql.NullInt64
		var lastReadAt sql.NullString

		if err := rows.Scan(
			&c.ID, &c.Title, &c.Author, &c.Description, &c.Language,
			&c.Genre, &c.Publisher, &year, &c.PageCount, &c.FileSize,
			&addedAt, &updatedAt, &c.Filename, &c.ComicType, &c.SeriesID, &c.SeriesTitle,
			&c.SectionTitle, &c.DisplayLabel, &c.CollectionSeriesTitle, &c.LastReadPage, &lastReadAt,
		); err != nil {
			continue
		}
		c.AddedAt = addedAt.UTC().Format(time.RFC3339)
		c.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		if year.Valid {
			c.Year = int(year.Int64)
		}
		if lastReadAt.Valid {
			c.LastReadAt = lastReadAt.String
		}
		c.Tags = []string{}
		comics = append(comics, c)
	}

	// 分批加载标签（避免 IN 参数超限）
	if len(comics) > 0 {
		ids := make([]string, len(comics))
		idx := make(map[string]int, len(comics))
		for i, c := range comics {
			ids[i] = c.ID
			idx[c.ID] = i
		}
		for start := 0; start < len(ids); start += batchSize {
			end := start + batchSize
			if end > len(ids) {
				end = len(ids)
			}
			batch := ids[start:end]
			ph := make([]string, len(batch))
			targs := make([]interface{}, len(batch))
			for i, id := range batch {
				ph[i] = "?"
				targs[i] = id
			}
			tagQuery := fmt.Sprintf(`
				SELECT ct."comicId", t."name"
				FROM "ComicTag" ct JOIN "Tag" t ON ct."tagId" = t."id"
				WHERE ct."comicId" IN (%s)
			`, strings.Join(ph, ","))
			tagRows, err := db.Query(tagQuery, targs...)
			if err == nil {
				for tagRows.Next() {
					var comicID, name string
					if tagRows.Scan(&comicID, &name) == nil {
						if i, ok := idx[comicID]; ok {
							comics[i].Tags = append(comics[i].Tags, name)
						}
					}
				}
				tagRows.Close()
			}
		}
	}
	if err := loadOPDSCollectionRefs(comics); err != nil {
		return nil, 0, err
	}
	if len(comics) > 0 {
		ids := make([]string, len(comics))
		for i := range comics {
			ids[i] = comics[i].ID
		}
		if summaries, edErr := GetEditionGroupsForComicIDs(ids, opts.UserID, opts.LibraryIDs, true); edErr == nil && len(summaries) > 0 {
			for i := range comics {
				summary, ok := summaries[comics[i].ID]
				if !ok || len(summary.Members) < 2 {
					continue
				}
				edRows := make([]OPDSEditionRow, 0, len(summary.Members))
				for _, m := range summary.Members {
					edRows = append(edRows, OPDSEditionRow{
						ComicID:  m.ComicID,
						Filename: m.Filename,
						Format:   m.Format,
						FileSize: m.FileSize,
					})
				}
				comics[i].Editions = edRows
			}
		}
	}

	return comics, total, nil
}

func loadOPDSCollectionRefs(comics []OPDSComicRow) error {
	if len(comics) == 0 {
		return nil
	}
	indices := make(map[string][]int, len(comics))
	ids := make([]string, 0, len(comics))
	for index := range comics {
		if _, exists := indices[comics[index].ID]; !exists {
			ids = append(ids, comics[index].ID)
		}
		indices[comics[index].ID] = append(indices[comics[index].ID], index)
		comics[index].CollectionRefs = []OPDSCollectionRef{}
	}

	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		queryArgs := make([]interface{}, len(batch))
		queryPlaceholders := make([]string, len(batch))
		for index, id := range batch {
			queryArgs[index] = id
			queryPlaceholders[index] = "?"
		}
		rows, err := db.Query(opdsCollectionMembersCTE+`
			SELECT member."comicId", g."id", g."name"
			FROM "OPDSCollectionMember" member
			JOIN "ComicGroup" g ON g."id" = member."groupId"
			WHERE member."membershipRank" = 1
			  AND member."comicId" IN (`+strings.Join(queryPlaceholders, ",")+`)
			ORDER BY member."comicId", g."sortOrder", g."shelfSortTitle", g."name", g."id"
		`, queryArgs...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var comicID string
			var ref OPDSCollectionRef
			if err := rows.Scan(&comicID, &ref.ID, &ref.Title); err != nil {
				rows.Close()
				return err
			}
			for _, index := range indices[comicID] {
				comics[index].CollectionRefs = append(comics[index].CollectionRefs, ref)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	return nil
}

// GetOPDSSeries returns series from comic libraries that still contain at least
// two downloadable, supported publications after applying library access.
func GetOPDSSeries(opts OPDSSeriesQueryOptions) ([]OPDSSeriesRow, int, error) {
	if len(opts.LibraryIDs) == 0 {
		return []OPDSSeriesRow{}, 0, nil
	}

	placeholders := make([]string, len(opts.LibraryIDs))
	args := make([]interface{}, 0, len(opts.LibraryIDs)+1)
	for i, id := range opts.LibraryIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	conditions := []string{
		`s."libraryId" IN (` + strings.Join(placeholders, ",") + `)`,
		`c."libraryId" = s."libraryId"`,
		`l."type" = 'comic'`,
		`l."enabled" = 1`,
		opdsPublicationFormatCondition("c"),
	}
	if opts.SeriesID != "" {
		conditions = append(conditions, `s."id" = ?`)
		args = append(args, opts.SeriesID)
	}

	fromWhere := `
		FROM "ComicSeries" s
		JOIN "Library" l ON l."id" = s."libraryId"
		JOIN "ComicSeriesItem" si ON si."seriesId" = s."id"
		JOIN "Comic" c ON c."id" = si."comicId"
		WHERE ` + strings.Join(conditions, " AND ")
	groupHaving := ` GROUP BY s."id" HAVING COUNT(DISTINCT c."id") >= ` + effectiveSeriesMinMembersSQL("l")

	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM (SELECT s."id" `+fromWhere+groupHaving+`)`, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT s."id", s."title", s."coverUrl",
		       COALESCE(NULLIF(MAX(CASE WHEN c."id" = s."coverComicId" THEN c."id" ELSE '' END), ''), MIN(c."id")),
		       COUNT(DISTINCT c."id"), s."updatedAt"
		` + fromWhere + groupHaving + ` ORDER BY s."sortTitle", s."title", s."id"`
	if opts.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", opts.Limit)
		if opts.Offset > 0 {
			query += fmt.Sprintf(" OFFSET %d", opts.Offset)
		}
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	series := make([]OPDSSeriesRow, 0)
	for rows.Next() {
		var item OPDSSeriesRow
		var updatedAt time.Time
		if err := rows.Scan(&item.ID, &item.Title, &item.CoverURL, &item.CoverComicID, &item.ItemCount, &updatedAt); err != nil {
			return nil, 0, err
		}
		item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		series = append(series, item)
	}
	return series, total, rows.Err()
}

// GetOPDSCollections returns curated collections containing at least one
// downloadable publication after applying the current user's library scope.
func GetOPDSCollections(opts OPDSCollectionQueryOptions) ([]OPDSCollectionRow, int, error) {
	if len(opts.LibraryIDs) == 0 {
		return []OPDSCollectionRow{}, 0, nil
	}

	libraryPlaceholders := make([]string, len(opts.LibraryIDs))
	args := make([]interface{}, 0, len(opts.LibraryIDs)+1)
	for index, libraryID := range opts.LibraryIDs {
		libraryPlaceholders[index] = "?"
		args = append(args, libraryID)
	}
	queryPrefix := opdsCollectionMembersCTE + `, "OPDSVisibleCollectionMember" AS (
		SELECT member.*,
		       ROW_NUMBER() OVER (
		           PARTITION BY member."groupId"
		           ORDER BY member."sourceOrder", member."outerSort", member."sectionSort",
		                    member."innerSort", member."comicId"
		       ) AS "visibleRank"
		FROM "OPDSCollectionMember" member
		JOIN "Comic" c ON c."id" = member."comicId"
		JOIN "Library" l ON l."id" = c."libraryId"
		WHERE member."membershipRank" = 1
		  AND c."libraryId" IN (` + strings.Join(libraryPlaceholders, ",") + `)
		  AND l."type" = 'comic'
		  AND l."enabled" = 1
		  AND ` + opdsPublicationFormatCondition("c") + `
	) `
	whereClause := ""
	if opts.CollectionID > 0 {
		whereClause = ` WHERE g."id" = ?`
		args = append(args, opts.CollectionID)
	}
	fromWhere := `
		FROM "ComicGroup" g
		JOIN "OPDSVisibleCollectionMember" member ON member."groupId" = g."id"
	` + whereClause

	var total int
	if err := db.QueryRow(queryPrefix+`SELECT COUNT(DISTINCT g."id") `+fromWhere, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := queryPrefix + `
		SELECT g."id", g."name", g."coverUrl",
		       COALESCE(MAX(CASE WHEN member."visibleRank" = 1 THEN member."comicId" ELSE '' END), ''),
		       COUNT(DISTINCT member."comicId"), g."updatedAt"
		` + fromWhere + `
		GROUP BY g."id"
		ORDER BY g."sortOrder", g."shelfSortTitle", g."name", g."id"`
	if opts.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", opts.Limit)
		if opts.Offset > 0 {
			query += fmt.Sprintf(" OFFSET %d", opts.Offset)
		}
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	collections := make([]OPDSCollectionRow, 0)
	for rows.Next() {
		var item OPDSCollectionRow
		var updatedAt time.Time
		if err := rows.Scan(
			&item.ID, &item.Title, &item.CoverURL, &item.CoverComicID, &item.ItemCount, &updatedAt,
		); err != nil {
			return nil, 0, err
		}
		item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		collections = append(collections, item)
	}
	return collections, total, rows.Err()
}

// ============================================================
// 同步查询
// ============================================================

// SyncComic 保存同步所需的最小漫画数据。
type SyncComic struct {
	ID           string
	Filename     string
	LastReadPage int
	LastReadAt   *time.Time
	IsFavorite   bool
	Rating       *int
	Tags         []string
}

// GetAllComicsForSync 返回所有漫画的同步所需数据。
func GetAllComicsForSync() ([]SyncComic, error) {
	rows, err := db.Query(`
		SELECT "id", "filename", "lastReadPage", "lastReadAt", "isFavorite", "rating"
		FROM "Comic"
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var comics []SyncComic
	for rows.Next() {
		var c SyncComic
		var lastReadAt sql.NullTime
		var rating sql.NullInt64
		var isFav int

		if err := rows.Scan(&c.ID, &c.Filename, &c.LastReadPage, &lastReadAt, &isFav, &rating); err != nil {
			continue
		}
		c.IsFavorite = isFav != 0
		if lastReadAt.Valid {
			c.LastReadAt = &lastReadAt.Time
		}
		if rating.Valid {
			v := int(rating.Int64)
			c.Rating = &v
		}
		c.Tags = []string{}
		comics = append(comics, c)
	}

	if len(comics) == 0 {
		return comics, nil
	}

	// 分批加载标签（避免 IN 参数超限）
	ids := make([]string, len(comics))
	idx := make(map[string]int, len(comics))
	for i, c := range comics {
		ids[i] = c.ID
		idx[c.ID] = i
	}
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		ph := make([]string, len(batch))
		args := make([]interface{}, len(batch))
		for i, id := range batch {
			ph[i] = "?"
			args[i] = id
		}
		tagQuery := fmt.Sprintf(`
			SELECT ct."comicId", t."name"
			FROM "ComicTag" ct JOIN "Tag" t ON ct."tagId" = t."id"
			WHERE ct."comicId" IN (%s)
		`, strings.Join(ph, ","))
		tagRows, err := db.Query(tagQuery, args...)
		if err == nil {
			for tagRows.Next() {
				var comicID, name string
				if tagRows.Scan(&comicID, &name) == nil {
					if i, ok := idx[comicID]; ok {
						comics[i].Tags = append(comics[i].Tags, name)
					}
				}
			}
			tagRows.Close()
		}
	}

	return comics, nil
}

// GetSyncComic 获取同步漫画信息。
func GetSyncComic(comicID string) (*SyncComic, error) {
	var c SyncComic
	var lastReadAt sql.NullTime
	var rating sql.NullInt64
	var isFav int

	err := db.QueryRow(`
		SELECT "id", "filename", "lastReadPage", "lastReadAt", "isFavorite", "rating"
		FROM "Comic" WHERE "id" = ?
	`, comicID).Scan(&c.ID, &c.Filename, &c.LastReadPage, &lastReadAt, &isFav, &rating)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.IsFavorite = isFav != 0
	if lastReadAt.Valid {
		c.LastReadAt = &lastReadAt.Time
	}
	if rating.Valid {
		v := int(rating.Int64)
		c.Rating = &v
	}

	// Load tags
	c.Tags = []string{}
	tagRows, err := db.Query(`
		SELECT t."name" FROM "ComicTag" ct JOIN "Tag" t ON ct."tagId" = t."id"
		WHERE ct."comicId" = ?
	`, comicID)
	if err == nil {
		defer tagRows.Close()
		for tagRows.Next() {
			var name string
			if tagRows.Scan(&name) == nil {
				c.Tags = append(c.Tags, name)
			}
		}
	}

	return &c, nil
}

// UpdateComicSync 更新同步状态。
func UpdateComicSync(comicID string, lastReadPage int, lastReadAt *time.Time, isFavorite bool, rating *int) error {
	isFav := 0
	if isFavorite {
		isFav = 1
	}
	_, err := db.Exec(`
		UPDATE "Comic" SET "lastReadPage" = ?, "lastReadAt" = ?, "isFavorite" = ?, "rating" = ?, "updatedAt" = ?
		WHERE "id" = ?
	`, lastReadPage, lastReadAt, isFav, rating, time.Now().UTC(), comicID)
	return err
}

// UpdateComicFields 更新漫画的任意字段。
func UpdateComicFields(comicID string, fields map[string]interface{}) error {
	if len(fields) == 0 {
		return nil
	}

	var setClauses []string
	var args []interface{}
	if title, ok := fields["title"]; ok {
		fields["titleSortKey"] = BuildTitleSortKey(fmt.Sprint(title))
	}
	for k, v := range fields {
		setClauses = append(setClauses, fmt.Sprintf(`"%s" = ?`, k))
		args = append(args, v)
	}
	setClauses = append(setClauses, `"updatedAt" = ?`)
	args = append(args, time.Now().UTC())
	args = append(args, comicID)

	query := fmt.Sprintf(`UPDATE "Comic" SET %s WHERE "id" = ?`, strings.Join(setClauses, ", "))
	_, err := db.Exec(query, args...)
	return err
}

// GetFavoriteComicTitles 获取用户收藏的漫画标题列表（用于 AI 推荐理由生成上下文）
func GetFavoriteComicTitles(limit int) ([]string, error) {
	if limit <= 0 {
		limit = 5
	}
	rows, err := db.Query(`SELECT "title" FROM "Comic" WHERE "isFavorite" = 1 ORDER BY "updatedAt" DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var titles []string
	for rows.Next() {
		var title string
		if rows.Scan(&title) == nil {
			titles = append(titles, title)
		}
	}
	return titles, nil
}

// parseSQLiteTime 尝试用多种格式解析 SQLite 返回的时间字符串。
// 用于 COALESCE 后驱动会返回 TEXT 而非自动转 time.Time 的场景。
func parseSQLiteTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999 -07:00",
		"2006-01-02 15:04:05.999999999-0700",
		"2006-01-02 15:04:05.999999999 -0700 MST",
		"2006-01-02 15:04:05 -0700 MST",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05Z",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	// 兜底：把空格替换为 T 再试一次
	if t, err := time.Parse(time.RFC3339Nano, strings.Replace(s, " ", "T", 1)); err == nil {
		return t
	}
	return time.Time{}
}

// formatNullableSQLiteTime normalizes non-empty SQLite timestamp strings to UTC RFC3339Nano.
func formatNullableSQLiteTime(raw sql.NullString) *string {
	if !raw.Valid {
		return nil
	}
	s := strings.TrimSpace(raw.String)
	if s == "" {
		return nil
	}
	if parsed := parseSQLiteTime(s); !parsed.IsZero() {
		v := parsed.UTC().Format(time.RFC3339Nano)
		return &v
	}
	return &s
}
