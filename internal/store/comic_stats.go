package store

import (
	"database/sql"
	"fmt"
	"hash/fnv"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// placeholders 生成 n 个 SQL 占位符 (?, ?, ...)，用于 IN 子句。
func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat("?,", n-1) + "?"
}

// ============================================================
// 阅读会话
// ============================================================

// RecordReadingActivity 幂等记录阅读活动，并可在同一事务内同步用户进度。
// activeSeconds 是客户端本次会话累计的有效阅读秒数，只取最大值，不做重复累加。
func RecordReadingActivity(comicID, userID, clientSessionID string, page, totalPages, activeSeconds, sequence int, finalize, trackProgress bool) error {
	return RecordReadingActivityWithPosition(comicID, userID, clientSessionID, page, totalPages, nil, activeSeconds, sequence, finalize, trackProgress)
}

// RecordReadingActivityWithPosition 支持同时记录章内位置偏移（0.0 ~ 1.0）。
func RecordReadingActivityWithPosition(comicID, userID, clientSessionID string, page, totalPages int, positionRatio *float64, activeSeconds, sequence int, finalize, trackProgress bool) error {
	if comicID == "" || userID == "" || clientSessionID == "" {
		return fmt.Errorf("comicId, userId and clientSessionId are required")
	}
	if activeSeconds < 0 {
		activeSeconds = 0
	}
	if sequence < 0 {
		sequence = 0
	}

	return runWriteTx("record-reading-activity", func(tx *sql.Tx) error {
		var pageCount int
		if err := tx.QueryRow(`SELECT "pageCount" FROM "Comic" WHERE "id" = ?`, comicID).Scan(&pageCount); err != nil {
			return err
		}
		effectiveTotal := totalPages
		if pageCount > 0 {
			effectiveTotal = pageCount
		}
		normPage := normalizePageIndex(page, effectiveTotal)
		clampedRatio := clampPositionRatio(positionRatio)
		now := time.Now().UTC()

		var sessionID int64
		var storedComicID string
		var storedDuration, storedSequence int
		err := tx.QueryRow(`
			SELECT "id", "comicId", "duration", "lastSequence" FROM "ReadingSession"
			WHERE "userId" = ? AND "clientSessionId" = ?
		`, userID, clientSessionID).Scan(&sessionID, &storedComicID, &storedDuration, &storedSequence)
		if err == sql.ErrNoRows {
			if trackProgress {
				if err := updateReadingProgressTx(tx, comicID, userID, normPage, effectiveTotal, clampedRatio, now); err != nil {
					return err
				}
			}
			var endedAt interface{}
			if finalize {
				endedAt = now
			}
			_, err = tx.Exec(`
				INSERT INTO "ReadingSession"
					("comicId", "userId", "clientSessionId", "startedAt", "lastActiveAt", "endedAt", "startPage", "endPage", "duration", "lastSequence")
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			`, comicID, userID, clientSessionID, now, now, endedAt, normPage, normPage, activeSeconds, sequence)
			if err != nil {
				return err
			}
			if activeSeconds > 0 {
				if err := incrementReadingTimeTx(tx, comicID, userID, activeSeconds); err != nil {
					return err
				}
			}
			return nil
		}
		if err != nil {
			return err
		}
		if storedComicID != comicID {
			return fmt.Errorf("clientSessionId belongs to another comic")
		}
		isCurrent := sequence > storedSequence
		if trackProgress && isCurrent {
			if err := updateReadingProgressTx(tx, comicID, userID, normPage, effectiveTotal, clampedRatio, now); err != nil {
				return err
			}
		}

		newDuration := activeSeconds
		if storedDuration > newDuration {
			newDuration = storedDuration
		}
		if isCurrent {
			if finalize {
				_, err = tx.Exec(`
					UPDATE "ReadingSession"
					SET "endPage" = ?, "duration" = ?, "lastActiveAt" = ?, "lastSequence" = ?, "endedAt" = COALESCE("endedAt", ?)
					WHERE "id" = ?
				`, normPage, newDuration, now, sequence, now, sessionID)
			} else {
				_, err = tx.Exec(`
					UPDATE "ReadingSession"
					SET "endPage" = ?, "duration" = ?, "lastActiveAt" = ?, "lastSequence" = ?
					WHERE "id" = ?
				`, normPage, newDuration, now, sequence, sessionID)
			}
		} else if finalize {
			_, err = tx.Exec(`
				UPDATE "ReadingSession"
				SET "duration" = ?, "lastActiveAt" = ?, "endedAt" = COALESCE("endedAt", ?)
				WHERE "id" = ?
			`, newDuration, now, now, sessionID)
		} else if newDuration > storedDuration {
			_, err = tx.Exec(`UPDATE "ReadingSession" SET "duration" = ?, "lastActiveAt" = ? WHERE "id" = ?`, newDuration, now, sessionID)
		}
		if err != nil {
			return err
		}
		if delta := newDuration - storedDuration; delta > 0 {
			if err := incrementReadingTimeTx(tx, comicID, userID, delta); err != nil {
				return err
			}
		}
		return nil
	})
}

func incrementReadingTimeTx(tx *sql.Tx, comicID, userID string, seconds int) error {
	if seconds <= 0 {
		return nil
	}
	if _, err := tx.Exec(`UPDATE "Comic" SET "totalReadTime" = "totalReadTime" + ? WHERE "id" = ?`, seconds, comicID); err != nil {
		return err
	}
	_, err := tx.Exec(`
		INSERT INTO "UserComicState" ("userId", "comicId", "totalReadTime")
		VALUES (?, ?, ?)
		ON CONFLICT("userId", "comicId") DO UPDATE SET "totalReadTime" = "totalReadTime" + ?
	`, userID, comicID, seconds, seconds)
	return err
}

// StartReadingSession 创建一个新的阅读会话。
func StartReadingSession(comicID string, startPage int, userID ...string) (int64, error) {
	uid := ""
	if len(userID) > 0 {
		uid = userID[0]
	}
	var pageCount int
	if err := db.QueryRow(`SELECT "pageCount" FROM "Comic" WHERE "id" = ?`, comicID).Scan(&pageCount); err != nil {
		return 0, err
	}
	startPage = normalizePageIndex(startPage, pageCount)

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := db.Exec(`
		INSERT INTO "ReadingSession" ("comicId", "userId", "startPage", "startedAt")
		VALUES (?, ?, ?, ?)
	`, comicID, uid, startPage, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// GetReadingSessionComicID 根据会话 ID 获取关联的漫画 ID。
func GetReadingSessionComicID(sessionID int) (string, error) {
	var comicID string
	err := db.QueryRow(`SELECT "comicId" FROM "ReadingSession" WHERE "id" = ?`, sessionID).Scan(&comicID)
	return comicID, err
}

// EndReadingSession 完成一个阅读会话并更新漫画的总阅读时间。
func EndReadingSession(sessionID int, endPage int, duration int, userID ...string) error {
	return runWriteTx("end-reading-session", func(tx *sql.Tx) error {
		var comicID, sessionUserID string
		var endedAt sql.NullTime
		var pageCount int
		err := tx.QueryRow(`
			SELECT rs."comicId", rs."userId", rs."endedAt", c."pageCount"
			FROM "ReadingSession" rs
			JOIN "Comic" c ON c."id" = rs."comicId"
			WHERE rs."id" = ?
		`, sessionID).Scan(&comicID, &sessionUserID, &endedAt, &pageCount)
		if err != nil {
			return err
		}
		if endedAt.Valid {
			return nil
		}

		normEndPage := normalizePageIndex(endPage, pageCount)
		dur := duration
		if dur < 0 {
			dur = 0
		}

		now := time.Now().UTC().Format(time.RFC3339)
		result, err := tx.Exec(`
			UPDATE "ReadingSession" SET "endedAt" = ?, "endPage" = ?, "duration" = ?
			WHERE "id" = ? AND "endedAt" IS NULL
		`, now, normEndPage, dur, sessionID)
		if err != nil {
			return err
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if updated == 0 {
			return nil
		}

		if _, err := tx.Exec(`
			UPDATE "Comic" SET "totalReadTime" = "totalReadTime" + ? WHERE "id" = ?
		`, dur, comicID); err != nil {
			return err
		}

		uid := sessionUserID
		if uid == "" && len(userID) > 0 {
			uid = userID[0]
		}
		if uid != "" {
			if _, err := tx.Exec(`
				INSERT INTO "UserComicState" ("userId", "comicId", "totalReadTime")
				VALUES (?, ?, ?)
				ON CONFLICT("userId", "comicId") DO UPDATE SET "totalReadTime" = "totalReadTime" + ?
			`, uid, comicID, dur, dur); err != nil {
				return err
			}
		}
		return nil
	})
}

// ============================================================
// 阅读统计
// ============================================================

// ReadingStatsResult 保存聚合的阅读统计数据。
type ReadingStatsResult struct {
	TotalReadTime   int                 `json:"totalReadTime"`
	TotalSessions   int                 `json:"totalSessions"`
	TotalComicsRead int                 `json:"totalComicsRead"`
	RecentSessions  []RecentSessionItem `json:"recentSessions"`
	DailyStats      []DailyStatItem     `json:"dailyStats"`
}

type RecentSessionItem struct {
	ID         int     `json:"id"`
	ComicID    string  `json:"comicId"`
	ComicTitle string  `json:"comicTitle"`
	StartedAt  string  `json:"startedAt"`
	EndedAt    *string `json:"endedAt"`
	Duration   int     `json:"duration"`
	StartPage  int     `json:"startPage"`
	EndPage    int     `json:"endPage"`
}

type DailyStatItem struct {
	Date     string `json:"date"`
	Duration int    `json:"duration"`
	Sessions int    `json:"sessions"`
}

// GetReadingStats 返回聚合的阅读统计数据（可按 userId 过滤）。
func GetReadingStats(userID ...string) (*ReadingStatsResult, error) {
	result := &ReadingStatsResult{
		RecentSessions: []RecentSessionItem{},
		DailyStats:     []DailyStatItem{},
	}
	startedAtExpr := normalizedSQLiteDateTimeExpr(`rs."startedAt"`)

	uidFilter := ""
	var args []interface{}
	if len(userID) > 0 && userID[0] != "" {
		uidFilter = ` AND rs."userId" = ?`
		args = append(args, userID[0])
	}

	// Recent 50 sessions
	rows, err := db.Query(`
		SELECT rs."id", rs."comicId", c."title", rs."startedAt", rs."endedAt",
		       rs."duration", rs."startPage", rs."endPage"
		FROM "ReadingSession" rs
		JOIN "Comic" c ON rs."comicId" = c."id"
		WHERE rs."duration" > 0`+uidFilter+`
		ORDER BY `+startedAtExpr+` DESC
		LIMIT 50
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var s RecentSessionItem
		var startedAt time.Time
		var endedAt sql.NullTime
		if err := rows.Scan(&s.ID, &s.ComicID, &s.ComicTitle, &startedAt, &endedAt, &s.Duration, &s.StartPage, &s.EndPage); err != nil {
			continue
		}
		s.StartedAt = startedAt.UTC().Format(time.RFC3339Nano)
		if endedAt.Valid {
			e := endedAt.Time.UTC().Format(time.RFC3339Nano)
			s.EndedAt = &e
		}
		result.RecentSessions = append(result.RecentSessions, s)
	}

	// Aggregates
	aggArgs := []interface{}{}
	aggFilter := ` WHERE "duration" > 0`
	if len(userID) > 0 && userID[0] != "" {
		aggFilter += ` AND "userId" = ?`
		aggArgs = append(aggArgs, userID[0])
	}
	db.QueryRow(`SELECT COALESCE(SUM("duration"), 0), COUNT(*) FROM "ReadingSession"`+aggFilter, aggArgs...).
		Scan(&result.TotalReadTime, &result.TotalSessions)

	db.QueryRow(`SELECT COUNT(DISTINCT "comicId") FROM "ReadingSession"`+aggFilter, aggArgs...).
		Scan(&result.TotalComicsRead)

	// Daily stats (last 30 days)
	thirtyDaysAgo := sqliteUTCDateTime(localDayStart(time.Now()).AddDate(0, 0, -30))
	dailyArgs := []interface{}{thirtyDaysAgo}
	dailyFilter := ""
	if len(userID) > 0 && userID[0] != "" {
		dailyFilter = ` AND rs."userId" = ?`
		dailyArgs = append(dailyArgs, userID[0])
	}
	dailyRows, err := db.Query(`
		SELECT DATE(`+startedAtExpr+`, 'localtime') as d, SUM(rs."duration"), COUNT(*)
		FROM "ReadingSession" rs
		WHERE `+startedAtExpr+` >= ? AND rs."duration" > 0`+dailyFilter+`
		GROUP BY d
		ORDER BY d ASC
	`, dailyArgs...)
	if err == nil {
		defer dailyRows.Close()
		for dailyRows.Next() {
			var ds DailyStatItem
			if dailyRows.Scan(&ds.Date, &ds.Duration, &ds.Sessions) == nil {
				result.DailyStats = append(result.DailyStats, ds)
			}
		}
	}

	return result, nil
}

// GetComicReadingHistory 返回单个漫画的最近 20 条阅读会话。
func GetComicReadingHistory(comicID string) ([]RecentSessionItem, error) {
	startedAtExpr := normalizedSQLiteDateTimeExpr(`rs."startedAt"`)
	rows, err := db.Query(`
		SELECT rs."id", rs."comicId", '' as title, rs."startedAt", rs."endedAt",
		       rs."duration", rs."startPage", rs."endPage"
		FROM "ReadingSession" rs
		WHERE rs."comicId" = ? AND rs."duration" > 0
		ORDER BY `+startedAtExpr+` DESC
		LIMIT 20
	`, comicID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []RecentSessionItem
	for rows.Next() {
		var s RecentSessionItem
		var startedAt time.Time
		var endedAt sql.NullTime
		if err := rows.Scan(&s.ID, &s.ComicID, &s.ComicTitle, &startedAt, &endedAt, &s.Duration, &s.StartPage, &s.EndPage); err != nil {
			continue
		}
		s.StartedAt = startedAt.UTC().Format(time.RFC3339Nano)
		if endedAt.Valid {
			e := endedAt.Time.UTC().Format(time.RFC3339Nano)
			s.EndedAt = &e
		}
		sessions = append(sessions, s)
	}
	if sessions == nil {
		sessions = []RecentSessionItem{}
	}
	return sessions, nil
}

// ============================================================
// 重复检测
// ============================================================

// DuplicateGroup 表示一组重复的漫画。
type DuplicateGroup struct {
	Reason     string               `json:"reason"`
	Confidence int                  `json:"confidence"` // 置信度 0-100
	Details    string               `json:"details"`    // 详细说明
	Comics     []DuplicateComicInfo `json:"comics"`
}

type DuplicateComicInfo struct {
	ID        string `json:"id"`
	Filename  string `json:"filename"`
	Title     string `json:"title"`
	FileSize  int64  `json:"fileSize"`
	PageCount int    `json:"pageCount"`
	AddedAt   string `json:"addedAt"`
	CoverURL  string `json:"coverUrl"`
	Author    string `json:"author,omitempty"`
	Genre     string `json:"genre,omitempty"`
	Format    string `json:"format,omitempty"` // cbz, cbr, pdf, zip 等
}

type dupComicRow struct {
	ID        string
	Filename  string
	Title     string
	FileSize  int64
	PageCount int
	AddedAt   time.Time
	Author    string
	Genre     string
	MD5Hash   string
}

func dupRowToInfo(c dupComicRow) DuplicateComicInfo {
	ext := strings.ToLower(filepath.Ext(c.Filename))
	if ext != "" {
		ext = ext[1:]
	}
	return DuplicateComicInfo{
		ID:        c.ID,
		Filename:  c.Filename,
		Title:     c.Title,
		FileSize:  c.FileSize,
		PageCount: c.PageCount,
		AddedAt:   c.AddedAt.UTC().Format(time.RFC3339Nano),
		CoverURL:  BuildComicCoverURL(c.ID),
		Author:    c.Author,
		Genre:     c.Genre,
		Format:    ext,
	}
}

func fetchDupComicRowsByIDs(ids []string) (map[string]dupComicRow, error) {
	result := make(map[string]dupComicRow, len(ids))
	for start := 0; start < len(ids); start += seriesMembershipBatchSize {
		end := start + seriesMembershipBatchSize
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		args := make([]interface{}, len(batch))
		for i, id := range batch {
			args[i] = id
		}
		rows, err := db.Query(`
			SELECT "id", "filename", "title", "fileSize", "pageCount", "addedAt",
			       COALESCE("author", ''), COALESCE("genre", ''), COALESCE("md5Hash", '')
			FROM "Comic"
			WHERE "id" IN (`+placeholders(len(batch))+`)
		`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var c dupComicRow
			if rows.Scan(&c.ID, &c.Filename, &c.Title, &c.FileSize, &c.PageCount, &c.AddedAt, &c.Author, &c.Genre, &c.MD5Hash) == nil {
				result[c.ID] = c
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return result, nil
}

func fnv64aHash(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

func titleQGrams(s string) []string {
	runes := []rune(s)
	n := len(runes)
	if n < 2 {
		return nil
	}
	seen := make(map[string]struct{}, n)
	grams := make([]string, 0, n)
	emit := func(q int) {
		for i := 0; i <= n-q; i++ {
			g := string(runes[i : i+q])
			if _, ok := seen[g]; !ok {
				seen[g] = struct{}{}
				grams = append(grams, g)
			}
		}
	}
	// Emit 2-grams for n<=6 and 3-grams for n>=6 so length-6 titles bridge both
	// 5<->6 (5/6=83.3%) and 6<->7 (6/7=85.7%) similarity boundaries with zero blind spot.
	if n <= 6 {
		emit(2)
	}
	if n >= 6 {
		emit(3)
	}
	return grams
}

// DetectDuplicates 通过多种策略查找重复漫画。
// 4 pass 检测：MD5 哈希（SQL GROUP BY）→ 大小+页数（SQL GROUP BY）→ 标准化标题（流式分批哈希）→ 模糊标题匹配（q-gram 倒排索引）。
// 避免在百万级书库中一次性加载全表或执行 O(N^2) 两两编辑距离对比。
func DetectDuplicates(comicsDir string, libraryIDs []string, filterLibraryIDs bool) ([]DuplicateGroup, error) {
	if filterLibraryIDs && len(libraryIDs) == 0 {
		return []DuplicateGroup{}, nil
	}

	var libFilterClause string
	var libArgs []interface{}
	if len(libraryIDs) > 0 {
		libFilterClause = `"libraryId" IN (` + placeholders(len(libraryIDs)) + `)`
		libArgs = make([]interface{}, len(libraryIDs))
		for i, id := range libraryIDs {
			libArgs[i] = id
		}
	}

	var groups []DuplicateGroup
	usedIDs := make(map[string]bool)

	// ─── Pass 1: MD5 哈希匹配（SQLite 侧利用 Comic_md5Hash_idx 预筛候选组）───
	// 排除空值及图片文件夹哨兵值 'folder'（md5Sync 会把图片文件夹标记为 'folder'）。
	{
		subWhere := `"md5Hash" != '' AND "md5Hash" != 'folder'`
		outerWhere := `c."md5Hash" IN (SELECT "md5Hash" FROM "Comic" WHERE ` + subWhere
		args := make([]interface{}, 0, len(libArgs)*2)
		if libFilterClause != "" {
			outerWhere += ` AND ` + libFilterClause
			args = append(args, libArgs...)
		}
		outerWhere += ` GROUP BY "md5Hash" HAVING COUNT(*) > 1)`
		if libFilterClause != "" {
			outerWhere += ` AND c.` + libFilterClause
			args = append(args, libArgs...)
		}
		rows, err := db.Query(`
			SELECT c."id", c."filename", c."title", c."fileSize", c."pageCount", c."addedAt",
			       COALESCE(c."author", ''), COALESCE(c."genre", ''), c."md5Hash"
			FROM "Comic" c
			WHERE `+outerWhere+`
			ORDER BY c."md5Hash", c."titleSortKey", c."title", c."id"
		`, args...)
		if err != nil {
			return nil, err
		}
		hashGroups := make(map[string][]dupComicRow)
		var hashOrder []string
		for rows.Next() {
			var c dupComicRow
			if rows.Scan(&c.ID, &c.Filename, &c.Title, &c.FileSize, &c.PageCount, &c.AddedAt, &c.Author, &c.Genre, &c.MD5Hash) == nil {
				if _, exists := hashGroups[c.MD5Hash]; !exists {
					hashOrder = append(hashOrder, c.MD5Hash)
				}
				hashGroups[c.MD5Hash] = append(hashGroups[c.MD5Hash], c)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()

		for _, h := range hashOrder {
			arr := hashGroups[h]
			if len(arr) > 1 {
				infos := make([]DuplicateComicInfo, 0, len(arr))
				for _, c := range arr {
					usedIDs[c.ID] = true
					infos = append(infos, dupRowToInfo(c))
				}
				groups = append(groups, DuplicateGroup{
					Reason:     "sameFile",
					Confidence: 100,
					Details:    fmt.Sprintf("MD5 hash identical (%s)", arr[0].MD5Hash),
					Comics:     infos,
				})
			}
		}
	}

	// ─── Pass 2: Same fileSize + pageCount（SQLite 侧利用 Comic_fileSize_pageCount_idx 预筛）───
	// 排除 fileSize <= 0 或尚未解析/解析失败（pageCount <= 0）的记录，避免大库入库期误判重复。
	{
		subSQL := `SELECT "fileSize", "pageCount" FROM "Comic" WHERE "fileSize" > 0 AND "pageCount" > 0`
		args := make([]interface{}, 0, len(libArgs)*2)
		if libFilterClause != "" {
			subSQL += ` AND ` + libFilterClause
			args = append(args, libArgs...)
		}
		subSQL += ` GROUP BY "fileSize", "pageCount" HAVING COUNT(*) > 1`
		outerSQL := `
			SELECT c."id", c."filename", c."title", c."fileSize", c."pageCount", c."addedAt",
			       COALESCE(c."author", ''), COALESCE(c."genre", ''), COALESCE(c."md5Hash", '')
			FROM "Comic" c
			JOIN (` + subSQL + `) d ON d."fileSize" = c."fileSize" AND d."pageCount" = c."pageCount"
			WHERE c."fileSize" > 0 AND c."pageCount" > 0
		`
		if libFilterClause != "" {
			outerSQL += ` AND c.` + libFilterClause
			args = append(args, libArgs...)
		}
		outerSQL += ` ORDER BY c."fileSize", c."pageCount", c."titleSortKey", c."title", c."id"`

		rows, err := db.Query(outerSQL, args...)
		if err != nil {
			return nil, err
		}
		type sizePageKey struct {
			size  int64
			pages int
		}
		sizePageGroups := make(map[sizePageKey][]dupComicRow)
		var spOrder []sizePageKey
		for rows.Next() {
			var c dupComicRow
			if rows.Scan(&c.ID, &c.Filename, &c.Title, &c.FileSize, &c.PageCount, &c.AddedAt, &c.Author, &c.Genre, &c.MD5Hash) == nil {
				if usedIDs[c.ID] {
					continue
				}
				k := sizePageKey{size: c.FileSize, pages: c.PageCount}
				if _, exists := sizePageGroups[k]; !exists {
					spOrder = append(spOrder, k)
				}
				sizePageGroups[k] = append(sizePageGroups[k], c)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()

		for _, k := range spOrder {
			arr := sizePageGroups[k]
			if len(arr) > 1 {
				infos := make([]DuplicateComicInfo, 0, len(arr))
				for _, c := range arr {
					usedIDs[c.ID] = true
					infos = append(infos, dupRowToInfo(c))
				}
				groups = append(groups, DuplicateGroup{
					Reason:     "sameSize",
					Confidence: 80,
					Details:    fmt.Sprintf("File size: %d bytes, Pages: %d", arr[0].FileSize, arr[0].PageCount),
					Comics:     infos,
				})
			}
		}
	}

	// ─── Pass 3: Normalized title（按 id 游标流式扫轻量 (id, title)，仅回查冲突桶）───
	const streamBatch = 2000
	const maxFuzzyCandidates = 100000
	type fuzzyRef struct {
		id         string
		normalized string
		runeLen    int
	}

	firstByHash := make(map[uint64]string)
	dupHashIDs := make(map[uint64][]string)
	var fuzzyRefs []fuzzyRef

	lastID := ""
	for {
		var query string
		var args []interface{}
		if libFilterClause != "" {
			query = `SELECT "id", "title" FROM "Comic" WHERE ` + libFilterClause + ` AND "id" > ? ORDER BY "id" ASC LIMIT ?`
			args = append(args, libArgs...)
			args = append(args, lastID, streamBatch)
		} else {
			query = `SELECT "id", "title" FROM "Comic" WHERE "id" > ? ORDER BY "id" ASC LIMIT ?`
			args = append(args, lastID, streamBatch)
		}
		rows, err := db.Query(query, args...)
		if err != nil {
			return nil, err
		}
		count := 0
		for rows.Next() {
			var id, title string
			if rows.Scan(&id, &title) != nil {
				continue
			}
			lastID = id
			count++
			if usedIDs[id] {
				continue
			}
			norm := normalizeTitle(title)
			if norm == "" {
				continue
			}
			h := fnv64aHash(norm)
			if firstID, exists := firstByHash[h]; exists {
				if len(dupHashIDs[h]) == 0 {
					dupHashIDs[h] = []string{firstID, id}
				} else {
					dupHashIDs[h] = append(dupHashIDs[h], id)
				}
			} else {
				firstByHash[h] = id
				rLen := utf8.RuneCountInString(norm)
				if rLen >= 3 && len(fuzzyRefs) < maxFuzzyCandidates {
					fuzzyRefs = append(fuzzyRefs, fuzzyRef{id: id, normalized: norm, runeLen: rLen})
				}
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		if count < streamBatch {
			break
		}
	}
	// Release hash map before hydrating candidate rows
	firstByHash = nil

	if len(dupHashIDs) > 0 {
		candidateIDs := make([]string, 0, len(dupHashIDs)*2)
		for _, ids := range dupHashIDs {
			candidateIDs = append(candidateIDs, ids...)
		}
		rowMap, err := fetchDupComicRowsByIDs(candidateIDs)
		if err != nil {
			return nil, err
		}
		titleMap := make(map[string][]dupComicRow, len(dupHashIDs))
		for _, ids := range dupHashIDs {
			for _, id := range ids {
				if c, ok := rowMap[id]; ok && !usedIDs[c.ID] {
					norm := normalizeTitle(c.Title)
					if norm != "" {
						titleMap[norm] = append(titleMap[norm], c)
					}
				}
			}
		}
		for norm, arr := range titleMap {
			if len(arr) > 1 {
				sort.Slice(arr, func(i, j int) bool {
					return arr[i].Title < arr[j].Title || (arr[i].Title == arr[j].Title && arr[i].ID < arr[j].ID)
				})
				infos := make([]DuplicateComicInfo, 0, len(arr))
				authors := make([]string, 0, len(arr))
				for _, c := range arr {
					usedIDs[c.ID] = true
					infos = append(infos, dupRowToInfo(c))
					authors = append(authors, c.Author)
				}
				confidence := 70
				if hasDuplicateAuthor(authors) {
					confidence = 85
				}
				groups = append(groups, DuplicateGroup{
					Reason:     "sameName",
					Confidence: confidence,
					Details:    fmt.Sprintf("Normalized title: %s", norm),
					Comics:     infos,
				})
			}
		}
	}

	// ─── Pass 4: Fuzzy title matching（长度带 + q-gram 倒排索引替代 O(N^2)）───
	filteredFuzzy := fuzzyRefs[:0]
	for _, fr := range fuzzyRefs {
		if !usedIDs[fr.id] {
			filteredFuzzy = append(filteredFuzzy, fr)
		}
	}
	fuzzyRefs = filteredFuzzy

	fuzzyUsed := make(map[int]bool)
	fuzzyGroups := make(map[int][]int) // groupID -> indices into fuzzyRefs
	groupCounter := 0
	candidateGroup := make(map[int]int)

	linkPair := func(i, j int) {
		if fuzzyUsed[i] && fuzzyUsed[j] {
			return
		}
		lenA, lenB := fuzzyRefs[i].runeLen, fuzzyRefs[j].runeLen
		// Length-band lower bound: sim >= 0.80 requires min/max >= 0.80
		if lenB*5 < lenA*4 || lenA*5 < lenB*4 {
			return
		}
		if titleSimilarity(fuzzyRefs[i].normalized, fuzzyRefs[j].normalized) >= 0.80 {
			gid, ok := candidateGroup[i]
			if !ok {
				gid = groupCounter
				groupCounter++
				candidateGroup[i] = gid
				fuzzyGroups[gid] = append(fuzzyGroups[gid], i)
				fuzzyUsed[i] = true
			}
			if _, already := candidateGroup[j]; !already {
				candidateGroup[j] = gid
				fuzzyGroups[gid] = append(fuzzyGroups[gid], j)
				fuzzyUsed[j] = true
			}
		}
	}

	if len(fuzzyRefs) <= 200 {
		for i := 0; i < len(fuzzyRefs); i++ {
			if fuzzyUsed[i] {
				continue
			}
			for j := i + 1; j < len(fuzzyRefs); j++ {
				if fuzzyUsed[j] {
					continue
				}
				linkPair(i, j)
			}
		}
	} else {
		const maxPostingList = 200
		inverted := make(map[string][]int, len(fuzzyRefs)*2)
		for i, fr := range fuzzyRefs {
			for _, g := range titleQGrams(fr.normalized) {
				list := inverted[g]
				if len(list) <= maxPostingList {
					inverted[g] = append(list, i)
				}
			}
		}
		for i, fr := range fuzzyRefs {
			if fuzzyUsed[i] {
				continue
			}
			seenPeer := make(map[int]struct{})
			for _, g := range titleQGrams(fr.normalized) {
				postings := inverted[g]
				if len(postings) > maxPostingList {
					continue // skip ultra-high-frequency stopword q-grams
				}
				for _, j := range postings {
					if j <= i || fuzzyUsed[j] {
						continue
					}
					if _, done := seenPeer[j]; done {
						continue
					}
					seenPeer[j] = struct{}{}
					linkPair(i, j)
				}
			}
		}
	}

	if len(fuzzyGroups) > 0 {
		fuzzyIDs := make([]string, 0, len(fuzzyGroups)*2)
		for _, idxs := range fuzzyGroups {
			if len(idxs) > 1 {
				for _, idx := range idxs {
					fuzzyIDs = append(fuzzyIDs, fuzzyRefs[idx].id)
				}
			}
		}
		rowMap, err := fetchDupComicRowsByIDs(fuzzyIDs)
		if err != nil {
			return nil, err
		}

		for _, idxs := range fuzzyGroups {
			if len(idxs) <= 1 {
				continue
			}
			infos := make([]DuplicateComicInfo, 0, len(idxs))
			titles := make([]string, 0, len(idxs))
			authors := make([]string, 0, len(idxs))
			for _, idx := range idxs {
				if c, ok := rowMap[fuzzyRefs[idx].id]; ok {
					infos = append(infos, dupRowToInfo(c))
					titles = append(titles, c.Title)
					authors = append(authors, c.Author)
				}
			}
			if len(infos) <= 1 {
				continue
			}
			minSim := 1.0
			for a := 0; a < len(idxs); a++ {
				for b := a + 1; b < len(idxs); b++ {
					s := titleSimilarity(fuzzyRefs[idxs[a]].normalized, fuzzyRefs[idxs[b]].normalized)
					if s < minSim {
						minSim = s
					}
				}
			}
			confidence := int(minSim * 65) // 0.80 → 52, 1.0 → 65
			if confidence < 40 {
				confidence = 40
			}
			if hasDuplicateAuthor(authors) {
				confidence += 15
				if confidence > 75 {
					confidence = 75
				}
			}
			groups = append(groups, DuplicateGroup{
				Reason:     "fuzzyName",
				Confidence: confidence,
				Details:    fmt.Sprintf("Titles: %s (similarity: %.0f%%)", strings.Join(titles, " ↔ "), minSim*100),
				Comics:     infos,
			})
		}
	}

	// 按置信度降序排序
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Confidence > groups[j].Confidence
	})

	if groups == nil {
		groups = []DuplicateGroup{}
	}
	return groups, nil
}

// hasDuplicateAuthor 检查作者列表中是否有相同的非空作者
func hasDuplicateAuthor(authors []string) bool {
	counts := make(map[string]int)
	for _, a := range authors {
		a = strings.TrimSpace(strings.ToLower(a))
		if a != "" {
			counts[a]++
		}
	}
	for _, cnt := range counts {
		if cnt >= 2 {
			return true
		}
	}
	return false
}

// titleSimilarity 计算两个标题的相似度 (0.0 ~ 1.0)，使用编辑距离。
func titleSimilarity(a, b string) float64 {
	if a == b {
		return 1.0
	}
	ra := []rune(a)
	rb := []rune(b)
	lenA := len(ra)
	lenB := len(rb)

	// 长度差异过大直接返回低相似度
	if lenA == 0 || lenB == 0 {
		return 0.0
	}
	lenDiff := lenA - lenB
	if lenDiff < 0 {
		lenDiff = -lenDiff
	}
	maxLen := lenA
	if lenB > maxLen {
		maxLen = lenB
	}
	if float64(lenDiff)/float64(maxLen) > 0.5 {
		return 0.0
	}

	// Levenshtein 距离（优化：只保留两行）
	prev := make([]int, lenB+1)
	curr := make([]int, lenB+1)
	for j := 0; j <= lenB; j++ {
		prev[j] = j
	}
	for i := 1; i <= lenA; i++ {
		curr[0] = i
		for j := 1; j <= lenB; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			curr[j] = min3(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	dist := prev[lenB]
	return 1.0 - float64(dist)/float64(maxLen)
}

func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}

// ============================================================
// 年度阅读报告
// ============================================================

// YearlyReadingReport 年度阅读报告数据。
type YearlyReadingReport struct {
	Year              int                     `json:"year"`
	TotalReadTime     int                     `json:"totalReadTime"`     // 总阅读时长(秒)
	TotalSessions     int                     `json:"totalSessions"`     // 总阅读次数
	TotalComicsRead   int                     `json:"totalComicsRead"`   // 阅读过的作品数
	TotalPagesRead    int                     `json:"totalPagesRead"`    // 翻阅总页数
	MonthlyStats      []MonthlyReadingStat    `json:"monthlyStats"`      // 月度统计
	TopComics         []TopReadComic          `json:"topComics"`         // 阅读时长Top10
	GenreDistribution []GenreDistributionItem `json:"genreDistribution"` // 类型分布
}

type MonthlyReadingStat struct {
	Month    int `json:"month"`
	Duration int `json:"duration"` // 秒
	Sessions int `json:"sessions"`
	Comics   int `json:"comics"`
}

type TopReadComic struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	ReadTime int    `json:"readTime"` // 秒
	Sessions int    `json:"sessions"`
}

type GenreDistributionItem struct {
	Genre    string `json:"genre"`
	Count    int    `json:"count"`
	ReadTime int    `json:"readTime"`
}

// GetYearlyReadingReport 查询指定年份的阅读统计，可按用户过滤。
func GetYearlyReadingReport(year int, userID ...string) (*YearlyReadingReport, error) {
	startDate := sqliteUTCDateTime(time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local))
	endDate := sqliteUTCDateTime(time.Date(year+1, time.January, 1, 0, 0, 0, 0, time.Local))
	startedAtExpr := normalizedSQLiteDateTimeExpr(`rs."startedAt"`)
	uid := ""
	if len(userID) > 0 {
		uid = userID[0]
	}
	userFilter := ""
	if uid != "" {
		userFilter = ` AND rs."userId" = ?`
	}
	queryArgs := func() []interface{} {
		args := []interface{}{startDate, endDate}
		if uid != "" {
			args = append(args, uid)
		}
		return args
	}

	report := &YearlyReadingReport{Year: year}

	// 1. 年度汇总
	err := db.QueryRow(`
		SELECT COALESCE(SUM("duration"), 0),
		       COUNT(*),
		       COUNT(DISTINCT "comicId"),
		       COALESCE(SUM("endPage" - "startPage"), 0)
		FROM "ReadingSession" rs
		WHERE `+startedAtExpr+` >= ? AND `+startedAtExpr+` < ? AND rs."duration" > 0`+userFilter,
		queryArgs()...).Scan(
		&report.TotalReadTime,
		&report.TotalSessions,
		&report.TotalComicsRead,
		&report.TotalPagesRead,
	)
	if err != nil {
		return nil, err
	}

	// 2. 月度统计
	rows, err := db.Query(`
		SELECT CAST(strftime('%m', `+startedAtExpr+`, 'localtime') AS INTEGER) as month,
		       COALESCE(SUM("duration"), 0),
		       COUNT(*),
		       COUNT(DISTINCT "comicId")
		FROM "ReadingSession" rs
		WHERE `+startedAtExpr+` >= ? AND `+startedAtExpr+` < ? AND rs."duration" > 0`+userFilter+`
		GROUP BY month ORDER BY month
	`, queryArgs()...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	monthMap := make(map[int]MonthlyReadingStat)
	for rows.Next() {
		var s MonthlyReadingStat
		if err := rows.Scan(&s.Month, &s.Duration, &s.Sessions, &s.Comics); err == nil {
			monthMap[s.Month] = s
		}
	}
	// 填充12个月
	for m := 1; m <= 12; m++ {
		if s, ok := monthMap[m]; ok {
			report.MonthlyStats = append(report.MonthlyStats, s)
		} else {
			report.MonthlyStats = append(report.MonthlyStats, MonthlyReadingStat{Month: m})
		}
	}

	// 3. Top 10 最多阅读的作品
	topRows, err := db.Query(`
		SELECT rs."comicId", COALESCE(c."title", rs."comicId"),
		       SUM(rs."duration"), COUNT(*)
		FROM "ReadingSession" rs
		LEFT JOIN "Comic" c ON c."id" = rs."comicId"
		WHERE `+startedAtExpr+` >= ? AND `+startedAtExpr+` < ? AND rs."duration" > 0`+userFilter+`
		GROUP BY rs."comicId"
		ORDER BY SUM(rs."duration") DESC
		LIMIT 10
	`, queryArgs()...)
	if err != nil {
		return nil, err
	}
	defer topRows.Close()

	for topRows.Next() {
		var tc TopReadComic
		if err := topRows.Scan(&tc.ID, &tc.Title, &tc.ReadTime, &tc.Sessions); err == nil {
			report.TopComics = append(report.TopComics, tc)
		}
	}
	if report.TopComics == nil {
		report.TopComics = []TopReadComic{}
	}

	// 4. 类型分布
	genreRows, err := db.Query(`
		SELECT COALESCE(c."genre", '未分类'),
		       COUNT(DISTINCT c."id"),
		       COALESCE(SUM(rs."duration"), 0)
		FROM "ReadingSession" rs
		LEFT JOIN "Comic" c ON c."id" = rs."comicId"
		WHERE `+startedAtExpr+` >= ? AND `+startedAtExpr+` < ? AND rs."duration" > 0`+userFilter+`
		GROUP BY c."genre"
		ORDER BY SUM(rs."duration") DESC
	`, queryArgs()...)
	if err != nil {
		return nil, err
	}
	defer genreRows.Close()

	for genreRows.Next() {
		var g GenreDistributionItem
		if err := genreRows.Scan(&g.Genre, &g.Count, &g.ReadTime); err == nil {
			report.GenreDistribution = append(report.GenreDistribution, g)
		}
	}
	if report.GenreDistribution == nil {
		report.GenreDistribution = []GenreDistributionItem{}
	}

	return report, nil
}
