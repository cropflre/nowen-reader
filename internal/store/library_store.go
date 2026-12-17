package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"path/filepath"

	"github.com/nowen-reader/nowen-reader/internal/model"
)

// ============================================================
// Library CRUD Operations
// ============================================================

// GetAllLibraries 获取所有书库
func GetAllLibraries() ([]model.Library, error) {
	rows, err := db.Query(`SELECT "id", "name", "type", COALESCE("seriesEnabled", 0), COALESCE("seriesDepth", 1), COALESCE("editionMergeScope", 'directory'), "rootPath", "enabled", "sortOrder", COALESCE("defaultAccess", "private"), "lastScanAt", "lastScanAdded", "lastScanTotal", "scanEnabled", "createdAt", "updatedAt" FROM "Library" ORDER BY "sortOrder", "name"`)
	if err != nil {
		return nil, err
	}

	var libraries []model.Library
	for rows.Next() {
		var lib model.Library
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&lib.ID, &lib.Name, &lib.Type, &lib.SeriesEnabled, &lib.SeriesDepth, &lib.EditionMergeScope, &lib.RootPath, &lib.Enabled, &lib.SortOrder, &lib.DefaultAccess, &lib.LastScanAt, &lib.LastScanAdded, &lib.LastScanTotal, &lib.ScanEnabled, &createdAt, &updatedAt); err != nil {
			continue
		}
		lib.SeriesEnabled, lib.SeriesDepth = normalizeLibrarySeriesConfig(lib.Type, lib.SeriesEnabled, lib.SeriesDepth)
		lib.EditionMergeScope = NormalizeEditionMergeScope(lib.EditionMergeScope)
		lib.CreatedAt = createdAt
		lib.UpdatedAt = updatedAt
		libraries = append(libraries, lib)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if err := attachLibraryRootPaths(libraries); err != nil {
		return nil, err
	}
	return libraries, nil
}

// GetScannableLibraries 获取所有启用且允许扫描的书库
func GetScannableLibraries() ([]model.Library, error) {
	rows, err := db.Query(`SELECT "id", "name", "type", COALESCE("seriesEnabled", 0), COALESCE("seriesDepth", 1), COALESCE("editionMergeScope", 'directory'), "rootPath", "enabled", "sortOrder", COALESCE("defaultAccess", "private"), "lastScanAt", "lastScanAdded", "lastScanTotal", "scanEnabled", "createdAt", "updatedAt" FROM "Library" WHERE "enabled" = 1 AND "scanEnabled" = 1 ORDER BY "sortOrder", "name"`)
	if err != nil {
		return nil, err
	}

	var libraries []model.Library
	for rows.Next() {
		var lib model.Library
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&lib.ID, &lib.Name, &lib.Type, &lib.SeriesEnabled, &lib.SeriesDepth, &lib.EditionMergeScope, &lib.RootPath, &lib.Enabled, &lib.SortOrder, &lib.DefaultAccess, &lib.LastScanAt, &lib.LastScanAdded, &lib.LastScanTotal, &lib.ScanEnabled, &createdAt, &updatedAt); err != nil {
			continue
		}
		lib.SeriesEnabled, lib.SeriesDepth = normalizeLibrarySeriesConfig(lib.Type, lib.SeriesEnabled, lib.SeriesDepth)
		lib.EditionMergeScope = NormalizeEditionMergeScope(lib.EditionMergeScope)
		lib.CreatedAt = createdAt
		lib.UpdatedAt = updatedAt
		libraries = append(libraries, lib)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if err := attachLibraryRootPaths(libraries); err != nil {
		return nil, err
	}
	return libraries, nil
}

// attachLibraryRootPaths loads extra root paths for all libraries in a single query
// after the parent rows cursor is closed, eliminating nested sql.Rows N+1 queries.
func attachLibraryRootPaths(libraries []model.Library) error {
	if len(libraries) == 0 {
		return nil
	}
	extraByLib := make(map[string][]string, len(libraries))
	rows, err := db.Query(`SELECT "libraryId", "rootPath" FROM "library_root_paths" ORDER BY "id"`)
	if err != nil {
		return fmt.Errorf("failed to load library root paths: %w", err)
	}
	for rows.Next() {
		var libID, p string
		if err := rows.Scan(&libID, &p); err != nil {
			rows.Close()
			return err
		}
		extraByLib[libID] = append(extraByLib[libID], p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for i := range libraries {
		extra := extraByLib[libraries[i].ID]
		libraries[i].RootPaths = make([]string, 0, 1+len(extra))
		libraries[i].RootPaths = append(libraries[i].RootPaths, libraries[i].RootPath)
		libraries[i].RootPaths = append(libraries[i].RootPaths, extra...)
	}
	return nil
}

// GetLibraryByID 根据ID获取书库
func GetLibraryByID(id string) (*model.Library, error) {
	var lib model.Library
	var createdAt, updatedAt time.Time
	err := db.QueryRow(`SELECT "id", "name", "type", COALESCE("seriesEnabled", 0), COALESCE("seriesDepth", 1), COALESCE("editionMergeScope", 'directory'), "rootPath", "enabled", "sortOrder", COALESCE("defaultAccess", "private"), "lastScanAt", "lastScanAdded", "lastScanTotal", "scanEnabled", "createdAt", "updatedAt" FROM "Library" WHERE "id" = ?`, id).Scan(
		&lib.ID, &lib.Name, &lib.Type, &lib.SeriesEnabled, &lib.SeriesDepth, &lib.EditionMergeScope, &lib.RootPath, &lib.Enabled, &lib.SortOrder, &lib.DefaultAccess, &lib.LastScanAt, &lib.LastScanAdded, &lib.LastScanTotal, &lib.ScanEnabled, &createdAt, &updatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lib.SeriesEnabled, lib.SeriesDepth = normalizeLibrarySeriesConfig(lib.Type, lib.SeriesEnabled, lib.SeriesDepth)
	lib.EditionMergeScope = NormalizeEditionMergeScope(lib.EditionMergeScope)
	lib.CreatedAt = createdAt
	lib.UpdatedAt = updatedAt
	// 填充 rootPaths（主路径 + 额外路径）
	extraPaths, err := GetLibraryRootPaths(lib.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get root paths for library %s: %w", lib.ID, err)
	}
	lib.RootPaths = append([]string{lib.RootPath}, extraPaths...)
	return &lib, nil
}

// CreateLibrary 创建新书库
func CreateLibrary(lib *model.Library) error {
	if lib.ID == "" {
		lib.ID = fmt.Sprintf("lib_%d", time.Now().UnixNano())
	}
	lib.SeriesEnabled, lib.SeriesDepth = normalizeLibrarySeriesConfig(lib.Type, lib.SeriesEnabled, lib.SeriesDepth)
	lib.EditionMergeScope = NormalizeEditionMergeScope(lib.EditionMergeScope)
	now := time.Now().UTC()
	lib.CreatedAt = now
	lib.UpdatedAt = now

	_, err := db.Exec(`INSERT INTO "Library" ("id", "name", "type", "seriesEnabled", "seriesDepth", "editionMergeScope", "rootPath", "enabled", "sortOrder", "defaultAccess", "lastScanAt", "lastScanAdded", "lastScanTotal", "scanEnabled", "createdAt", "updatedAt")
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		lib.ID, lib.Name, lib.Type, lib.SeriesEnabled, lib.SeriesDepth, lib.EditionMergeScope, lib.RootPath, lib.Enabled, lib.SortOrder, lib.DefaultAccess, lib.LastScanAt, lib.LastScanAdded, lib.LastScanTotal, lib.ScanEnabled, lib.CreatedAt, lib.UpdatedAt)
	if err != nil {
		return err
	}

	// 保存 rootPaths 到关联表（排除主路径，避免重复）
	if len(lib.RootPaths) > 0 {
		return SetLibraryRootPaths(lib.ID, lib.RootPaths, lib.RootPath)
	}
	return nil
}

// UpdateLibrary 更新书库信息
func UpdateLibrary(lib *model.Library) error {
	lib.SeriesEnabled, lib.SeriesDepth = normalizeLibrarySeriesConfig(lib.Type, lib.SeriesEnabled, lib.SeriesDepth)
	lib.EditionMergeScope = NormalizeEditionMergeScope(lib.EditionMergeScope)
	lib.UpdatedAt = time.Now().UTC()
	_, err := db.Exec(`UPDATE "Library" SET "name" = ?, "type" = ?, "seriesEnabled" = ?, "seriesDepth" = ?, "editionMergeScope" = ?, "rootPath" = ?, "enabled" = ?, "sortOrder" = ?, "defaultAccess" = ?, "lastScanAt" = ?, "lastScanAdded" = ?, "lastScanTotal" = ?, "scanEnabled" = ?, "updatedAt" = ?
		WHERE "id" = ?`,
		lib.Name, lib.Type, lib.SeriesEnabled, lib.SeriesDepth, lib.EditionMergeScope, lib.RootPath, lib.Enabled, lib.SortOrder, lib.DefaultAccess, lib.LastScanAt, lib.LastScanAdded, lib.LastScanTotal, lib.ScanEnabled, lib.UpdatedAt, lib.ID)
	if err != nil {
		return err
	}

	// 更新 rootPaths 关联表（排除主路径，避免重复）
	if lib.RootPaths != nil {
		if err := SetLibraryRootPaths(lib.ID, lib.RootPaths, lib.RootPath); err != nil {
			return err
		}
	}
	_ = ClearLibraryDirSnapshots(lib.ID)
	return nil
}

// UpdateLibraryScanStatus 更新书库的扫描状态信息
func UpdateLibraryScanStatus(libraryID string, added int, total int) error {
	_, err := db.Exec(`UPDATE "Library" SET "lastScanAt" = CURRENT_TIMESTAMP, "lastScanAdded" = ?, "lastScanTotal" = ?, "updatedAt" = CURRENT_TIMESTAMP WHERE "id" = ?`,
		added, total, libraryID)
	return err
}

// GetLibraryRootPaths 获取书库的所有额外根目录路径（不包含主路径 rootPath）
func GetLibraryRootPaths(libraryID string) ([]string, error) {
	rows, err := db.Query(`SELECT "rootPath" FROM "library_root_paths" WHERE "libraryId" = ? ORDER BY "id"`, libraryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			continue
		}
		paths = append(paths, path)
	}
	return paths, rows.Err()
}

// SetLibraryRootPaths 设置书库的额外根目录路径（替换所有现有路径）
// 注意：此函数只管理 library_root_paths 表，不修改主路径 rootPath
// 主路径由 Library.rootPath 列单独管理，不存储在 library_root_paths 表中
func SetLibraryRootPaths(libraryID string, paths []string, mainRootPath string) error {
	if err := runWriteTx("set-library-root-paths", func(tx *sql.Tx) error {
		// 删除现有记录
		if _, err := tx.Exec(`DELETE FROM "library_root_paths" WHERE "libraryId" = ?`, libraryID); err != nil {
			return err
		}

		// 插入新记录（排除主路径，避免重复）
		if len(paths) > 0 {
			stmt, err := tx.Prepare(`INSERT OR IGNORE INTO "library_root_paths"("libraryId", "rootPath") VALUES (?, ?)`)
			if err != nil {
				return err
			}
			defer stmt.Close()

			for _, path := range paths {
				if path != "" && path != mainRootPath {
					if _, err := stmt.Exec(libraryID, path); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	_ = ClearLibraryDirSnapshots(libraryID)
	return nil
}

// DeleteLibrary 删除书库
func DeleteLibrary(id string) error {
	// 首先检查是否有漫画关联到此书库
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM "Comic" WHERE "libraryId" = ?`, id).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("cannot delete library with %d comics. Move or delete comics first", count)
	}

	// 删除书库（级联删除 UserLibraryAccess）
	_, err = db.Exec(`DELETE FROM "Library" WHERE "id" = ?`, id)
	if err == nil {
		_ = ClearLibraryDirSnapshots(id)
	}
	return err
}

// ============================================================
// FindOrCreateLibrary 根据rootPath查找书库，不存在则自动创建。
// 用于扫描器自动为每个扫描目录创建对应的书库。
// 查找时同时检查主路径 rootPath 和关联表 library_root_paths。
func FindOrCreateLibrary(rootPath string, libType string) (*model.Library, error) {
	// 先按主路径 rootPath 查找
	var lib model.Library
	err := db.QueryRow(`SELECT "id", "name", "type", COALESCE("seriesEnabled", 0), COALESCE("seriesDepth", 1), COALESCE("editionMergeScope", 'directory'), "rootPath", "enabled", "sortOrder", COALESCE("defaultAccess", "private"), "lastScanAt", "lastScanAdded", "lastScanTotal", "scanEnabled", "createdAt", "updatedAt" FROM "Library" WHERE "rootPath" = ?`, rootPath).Scan(
		&lib.ID, &lib.Name, &lib.Type, &lib.SeriesEnabled, &lib.SeriesDepth, &lib.EditionMergeScope, &lib.RootPath, &lib.Enabled, &lib.SortOrder, &lib.DefaultAccess, &lib.LastScanAt, &lib.LastScanAdded, &lib.LastScanTotal, &lib.ScanEnabled, &lib.CreatedAt, &lib.UpdatedAt)
	if err == nil {
		lib.SeriesEnabled, lib.SeriesDepth = normalizeLibrarySeriesConfig(lib.Type, lib.SeriesEnabled, lib.SeriesDepth)
		lib.EditionMergeScope = NormalizeEditionMergeScope(lib.EditionMergeScope)
		extraPaths, pathErr := GetLibraryRootPaths(lib.ID)
		if pathErr != nil {
			return nil, fmt.Errorf("failed to get root paths for library %s: %w", lib.ID, pathErr)
		}
		lib.RootPaths = append([]string{lib.RootPath}, extraPaths...)
		return &lib, nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}

	// 再按关联表 library_root_paths 查找
	var libraryID string
	err = db.QueryRow(`SELECT "libraryId" FROM "library_root_paths" WHERE "rootPath" = ?`, rootPath).Scan(&libraryID)
	if err == nil {
		// 找到了，获取完整的 library 信息
		return GetLibraryByID(libraryID)
	}
	if err != sql.ErrNoRows {
		return nil, err
	}

	// 不存在，自动创建
	name := filepath.Base(rootPath)
	if name == "" || name == "." || name == "/" {
		name = rootPath
	}
	lib = model.Library{
		ID:                fmt.Sprintf("lib_%d", time.Now().UnixNano()),
		Name:              name,
		Type:              libType,
		SeriesDepth:       DefaultLibrarySeriesDepth,
		EditionMergeScope: EditionMergeScopeDirectory,
		RootPath:          rootPath,
		Enabled:           true,
		DefaultAccess:     "private",
		ScanEnabled:       true,
	}
	if err := CreateLibrary(&lib); err != nil {
		return nil, err
	}
	return &lib, nil
}

// UserLibraryAccess CRUD
// ============================================================

// GetUserLibraryAccess 获取用户的所有书库访问权限
func GetUserLibraryAccess(userID string) ([]model.UserLibraryAccess, error) {
	rows, err := db.Query(`SELECT "userId", "libraryId", "canView", "canDownload", "canManage", "createdAt"
		FROM "UserLibraryAccess" WHERE "userId" = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var accesses []model.UserLibraryAccess
	for rows.Next() {
		var access model.UserLibraryAccess
		var createdAt time.Time
		if err := rows.Scan(&access.UserID, &access.LibraryID, &access.CanView, &access.CanDownload, &access.CanManage, &createdAt); err != nil {
			continue
		}
		access.CreatedAt = createdAt
		accesses = append(accesses, access)
	}
	return accesses, nil
}

// GetUserAccessibleLibraryIDs 获取用户可访问的书库ID列表
func GetUserAccessibleLibraryIDs(userID string) ([]string, error) {
	// 首先检查用户是否是管理员
	var role string
	err := db.QueryRow(`SELECT "role" FROM "User" WHERE "id" = ?`, userID).Scan(&role)
	if err != nil {
		return nil, err
	}

	// 管理员可以访问所有书库
	if role == "admin" {
		var ids []string
		rows, err := db.Query(`SELECT "id" FROM "Library" WHERE "enabled" = 1`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err == nil {
				ids = append(ids, id)
			}
		}
		return ids, nil
	}

	// 普通用户可以访问：公开书库 + 直接授权 + 用户组继承
	rows, err := db.Query(`SELECT DISTINCT "id" FROM "Library" WHERE "enabled" = 1 AND (
		"defaultAccess" = 'public'
		OR "id" IN (SELECT "libraryId" FROM "UserLibraryAccess" WHERE "userId" = ? AND "canView" = 1)
		OR "id" IN (
			SELECT gla."libraryId" FROM "GroupLibraryAccess" gla
			JOIN "UserGroupMember" ugm ON ugm."groupId" = gla."groupId"
			WHERE ugm."userId" = ? AND gla."canView" = 1
		)
	)`, userID, userID)
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// GetUserDownloadableLibraryIDs returns enabled libraries whose content the
// user may acquire. Public visibility does not imply download permission.
func GetUserDownloadableLibraryIDs(userID string) ([]string, error) {
	if userID == "" {
		return []string{}, nil
	}

	var role string
	if err := db.QueryRow(`SELECT "role" FROM "User" WHERE "id" = ?`, userID).Scan(&role); err != nil {
		return nil, err
	}

	var (
		rows *sql.Rows
		err  error
	)
	if role == "admin" {
		rows, err = db.Query(`SELECT "id" FROM "Library" WHERE "enabled" = 1`)
	} else {
		rows, err = db.Query(`
			SELECT DISTINCT l."id"
			FROM "Library" l
			WHERE l."enabled" = 1 AND (
				EXISTS (
					SELECT 1 FROM "UserLibraryAccess" ula
					WHERE ula."userId" = ? AND ula."libraryId" = l."id" AND ula."canDownload" = 1
				)
				OR EXISTS (
					SELECT 1
					FROM "GroupLibraryAccess" gla
					JOIN "UserGroupMember" ugm ON ugm."groupId" = gla."groupId"
					WHERE ugm."userId" = ? AND gla."libraryId" = l."id" AND gla."canDownload" = 1
				)
			)
		`, userID, userID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

// SetUserLibraryAccess 设置用户的书库访问权限
func SetUserLibraryAccess(userID string, accessList []LibraryAccessReq) error {
	return runWriteTx("set-user-library-access", func(tx *sql.Tx) error {
		// 删除现有权限
		if _, err := tx.Exec(`DELETE FROM "UserLibraryAccess" WHERE "userId" = ?`, userID); err != nil {
			return err
		}

		// 插入新权限
		stmt, err := tx.Prepare(`INSERT INTO "UserLibraryAccess" ("userId", "libraryId", "canView", "canDownload", "canManage", "createdAt") VALUES (?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		now := time.Now().UTC()
		for _, access := range accessList {
			if access.CanDownload || access.CanManage {
				access.CanView = true
			}
			if _, err := stmt.Exec(userID, access.LibraryID, access.CanView, access.CanDownload, access.CanManage, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// UserCanViewLibrary 检查用户是否有权访问指定书库。
// 语义与 GetUserAccessibleLibraryIDs 完全一致：
//   - admin 可访问所有 enabled 书库
//   - enabled=0 的书库普通用户不可访问
//   - defaultAccess='public' 的 enabled 书库普通用户可访问
//   - UserLibraryAccess.canView=1 可访问
//   - 用户所在 UserGroup 的 GroupLibraryAccess.canView=1 可访问
func UserCanViewLibrary(userID, libraryID string) (bool, error) {
	// 管理员可以访问所有 enabled 书库
	var role string
	err := db.QueryRow(`SELECT "role" FROM "User" WHERE "id" = ?`, userID).Scan(&role)
	if err != nil {
		return false, err
	}
	if role == "admin" {
		var enabled bool
		err := db.QueryRow(`SELECT "enabled" FROM "Library" WHERE "id" = ?`, libraryID).Scan(&enabled)
		if err == sql.ErrNoRows {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return enabled, nil
	}

	// 普通用户：检查书库是否 enabled 且满足任一授权条件
	var count int
	err = db.QueryRow(`SELECT COUNT(*) FROM "Library" WHERE "id" = ? AND "enabled" = 1 AND (
		"defaultAccess" = 'public'
		OR "id" IN (SELECT "libraryId" FROM "UserLibraryAccess" WHERE "userId" = ? AND "canView" = 1)
		OR "id" IN (
			SELECT gla."libraryId" FROM "GroupLibraryAccess" gla
			JOIN "UserGroupMember" ugm ON ugm."groupId" = gla."groupId"
			WHERE ugm."userId" = ? AND gla."canView" = 1
		)
	)`, libraryID, userID, userID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// UserCanDownloadLibrary 检查用户是否可以下载指定书库的内容。
// 规则：
//   - admin 对 enabled 书库返回 true
//   - public 书库不自动给 canDownload
//   - UserLibraryAccess.canDownload = 1 返回 true
//   - GroupLibraryAccess.canDownload = 1 返回 true（用户组继承）
func UserCanDownloadLibrary(userID, libraryID string) (bool, error) {
	if userID == "" || libraryID == "" {
		return false, nil
	}

	// 管理员可以下载所有 enabled 书库的内容
	var role string
	err := db.QueryRow(`SELECT "role" FROM "User" WHERE "id" = ?`, userID).Scan(&role)
	if err != nil {
		return false, err
	}
	if role == "admin" {
		var enabled bool
		err := db.QueryRow(`SELECT "enabled" FROM "Library" WHERE "id" = ?`, libraryID).Scan(&enabled)
		if err == sql.ErrNoRows {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return enabled, nil
	}

	// 普通用户：public 不自动给 canDownload
	// 检查直接授权 OR 用户组继承
	var count int
	err = db.QueryRow(`SELECT COUNT(*) FROM "Library" WHERE "id" = ? AND "enabled" = 1 AND (
		"id" IN (SELECT "libraryId" FROM "UserLibraryAccess" WHERE "userId" = ? AND "canDownload" = 1)
		OR "id" IN (
			SELECT gla."libraryId" FROM "GroupLibraryAccess" gla
			JOIN "UserGroupMember" ugm ON ugm."groupId" = gla."groupId"
			WHERE ugm."userId" = ? AND gla."canDownload" = 1
		)
	)`, libraryID, userID, userID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// UserCanManageLibrary 检查用户是否可以管理指定书库的内容。
// 规则：
//   - admin 对 enabled 书库返回 true
//   - public 书库不自动给 canManage
//   - UserLibraryAccess.canManage = 1 返回 true
//   - GroupLibraryAccess.canManage = 1 返回 true（用户组继承）
func UserCanManageLibrary(userID, libraryID string) (bool, error) {
	if userID == "" || libraryID == "" {
		return false, nil
	}

	// 管理员可以管理所有 enabled 书库的内容
	var role string
	err := db.QueryRow(`SELECT "role" FROM "User" WHERE "id" = ?`, userID).Scan(&role)
	if err != nil {
		return false, err
	}
	if role == "admin" {
		var enabled bool
		err := db.QueryRow(`SELECT "enabled" FROM "Library" WHERE "id" = ?`, libraryID).Scan(&enabled)
		if err == sql.ErrNoRows {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return enabled, nil
	}

	// 普通用户：public 不自动给 canManage
	// 检查直接授权 OR 用户组继承
	var count int
	err = db.QueryRow(`SELECT COUNT(*) FROM "Library" WHERE "id" = ? AND "enabled" = 1 AND (
		"id" IN (SELECT "libraryId" FROM "UserLibraryAccess" WHERE "userId" = ? AND "canManage" = 1)
		OR "id" IN (
			SELECT gla."libraryId" FROM "GroupLibraryAccess" gla
			JOIN "UserGroupMember" ugm ON ugm."groupId" = gla."groupId"
			WHERE ugm."userId" = ? AND gla."canManage" = 1
		)
	)`, libraryID, userID, userID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// UserCanDownloadComic 检查用户是否可以下载指定漫画。
// 与 UserCanViewComic 不同：旧数据（无 libraryId）默认拒绝。
func UserCanDownloadComic(userID, comicID string) (bool, error) {
	if userID == "" || comicID == "" {
		return false, nil
	}

	var libraryID sql.NullString
	err := db.QueryRow(`SELECT "libraryId" FROM "Comic" WHERE "id" = ?`, comicID).Scan(&libraryID)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	// 旧数据（无 libraryId）：canDownload 默认拒绝
	if !libraryID.Valid || libraryID.String == "" {
		return false, nil
	}

	// 书库不存在：默认拒绝
	var exists int
	if err := db.QueryRow(`SELECT COUNT(*) FROM "Library" WHERE "id" = ?`, libraryID.String).Scan(&exists); err != nil || exists == 0 {
		return false, nil
	}

	return UserCanDownloadLibrary(userID, libraryID.String)
}

// UserCanManageComic 检查用户是否可以管理指定漫画。
// 与 UserCanViewComic 不同：旧数据（无 libraryId）默认拒绝。
func UserCanManageComic(userID, comicID string) (bool, error) {
	if userID == "" || comicID == "" {
		return false, nil
	}

	var libraryID sql.NullString
	err := db.QueryRow(`SELECT "libraryId" FROM "Comic" WHERE "id" = ?`, comicID).Scan(&libraryID)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	// 旧数据（无 libraryId）：canManage 默认拒绝
	if !libraryID.Valid || libraryID.String == "" {
		return false, nil
	}

	// 书库不存在：默认拒绝
	var exists int
	if err := db.QueryRow(`SELECT COUNT(*) FROM "Library" WHERE "id" = ?`, libraryID.String).Scan(&exists); err != nil || exists == 0 {
		return false, nil
	}

	return UserCanManageLibrary(userID, libraryID.String)
}

// UserCanViewComic 检查用户是否有权访问指定漫画
func UserCanViewComic(userID, comicID string) (bool, error) {
	// 获取漫画的书库ID（可能为 NULL，旧数据兼容）
	var libraryID sql.NullString
	err := db.QueryRow(`SELECT "libraryId" FROM "Comic" WHERE "id" = ?`, comicID).Scan(&libraryID)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	// 旧数据/脏数据不能向普通用户兜底放行；管理员保留处理入口。
	if !libraryID.Valid || libraryID.String == "" {
		var role string
		if err := GetUserRole(userID, &role); err != nil {
			return false, err
		}
		return role == "admin", nil
	}

	// 书库不存在同样只允许管理员进入处理。
	var exists int
	if err := db.QueryRow(`SELECT COUNT(*) FROM "Library" WHERE "id" = ?`, libraryID.String).Scan(&exists); err != nil || exists == 0 {
		if err != nil {
			return false, err
		}
		var role string
		if err := GetUserRole(userID, &role); err != nil {
			return false, err
		}
		return role == "admin", nil
	}

	return UserCanViewLibrary(userID, libraryID.String)
}

// GetLibraryComicCount 获取书库中的漫画数量
func GetLibraryComicCount(libraryID string) (int, error) {
	if libraryID != "" {
		if cached, ok, err := ensureLibraryCountCacheFresh([]string{libraryID}); err == nil && ok {
			if row, exists := cached[libraryID]; exists {
				return row.ComicCount, nil
			}
		}
	}
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM "Comic" WHERE "libraryId" = ?`, libraryID).Scan(&count)
	return count, err
}

// CountNovelsByLibraryID returns the number of novels (contentType=novel) in a library.
func CountNovelsByLibraryID(libraryID string) (int, error) {
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM "Comic" WHERE "libraryId" = ? AND "contentType" = 'novel'`, libraryID).Scan(&count)
	return count, err
}

// GetLibraryContentCounts returns comic / novel / total counts for a library.
func GetLibraryContentCounts(libraryID string) (comicCount int, novelCount int, totalCount int, err error) {
	comicCount, err = GetLibraryComicCount(libraryID)
	if err != nil {
		return 0, 0, 0, err
	}
	novelCount, err = CountNovelsByLibraryID(libraryID)
	if err != nil {
		return comicCount, 0, 0, err
	}
	totalCount = comicCount
	return comicCount, novelCount, totalCount, nil
}

// AccessibleLibrary is a lightweight library representation for the accessible-libraries API.
type AccessibleLibrary struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Type              string `json:"type"`
	SeriesEnabled     bool   `json:"seriesEnabled"`
	SeriesDepth       int    `json:"seriesDepth"`
	EditionMergeScope string `json:"editionMergeScope"`
	Enabled           bool   `json:"enabled"`
	DefaultAccess     string `json:"defaultAccess"`
	ComicCount        int    `json:"comicCount"`
	ShelfCount        int    `json:"shelfCount"`
	CanManage         bool   `json:"canManage"`
}

// LibraryCountStats holds physical item count and logical shelf count for a library.
type LibraryCountStats struct {
	ComicCount int
	ShelfCount int
}

func libraryCountsCTESQL() string {
	return `WITH counts AS (
        SELECT "libraryId", COUNT(*) AS n FROM "Comic" GROUP BY "libraryId"
    ), valid_series AS (
        SELECT s."id", s."libraryId", COUNT(*) - 1 AS saving
        FROM "ComicSeries" s
        JOIN "Library" l ON l."id" = s."libraryId"
        JOIN "ComicSeriesItem" si ON si."seriesId" = s."id"
        CROSS JOIN "Comic" c ON c."id" = si."comicId" AND c."libraryId" = s."libraryId"
        WHERE ` + librarySeriesContentMatchSQL("l", "c") + `
        GROUP BY s."id" HAVING COUNT(*) >= ` + effectiveSeriesMinMembersSQL("l") + `
    ), edition_grouped AS (
        SELECT c."libraryId", COUNT(DISTINCT bei."comicId") - 1 AS saving
        FROM "BookEditionItem" bei
        JOIN "Comic" c ON c."id" = bei."comicId"
        LEFT JOIN "ComicSeriesItem" si ON si."comicId" = c."id"
        LEFT JOIN valid_series vs ON vs."id" = si."seriesId" AND vs."libraryId" = c."libraryId"
        WHERE vs."id" IS NULL
        GROUP BY c."libraryId", bei."groupId"
        HAVING COUNT(DISTINCT bei."comicId") >= 2
    ), combined_savings AS (
        SELECT "libraryId", saving FROM valid_series
        UNION ALL
        SELECT "libraryId", saving FROM edition_grouped
    ), savings AS (
        SELECT "libraryId", SUM(saving) AS n FROM combined_savings GROUP BY "libraryId"
    )`
}

// GetAllLibraryCounts computes physical and logical shelf counts for all libraries.
// Uses materialized LibraryCountCache when available (falling back to live CTE SQL).
func GetAllLibraryCounts() (map[string]LibraryCountStats, error) {
	if cached, ok, err := ensureLibraryCountCacheFresh(nil); err == nil && ok {
		result := make(map[string]LibraryCountStats, len(cached))
		for id, row := range cached {
			result[id] = LibraryCountStats{
				ComicCount: row.ComicCount,
				ShelfCount: row.ShelfCount,
			}
		}
		return result, nil
	}

	rows, err := db.Query(libraryCountsCTESQL() + ` SELECT l."id", COALESCE(c.n, 0), COALESCE(c.n, 0) - COALESCE(s.n, 0)
        FROM "Library" l LEFT JOIN counts c ON c."libraryId" = l."id"
        LEFT JOIN savings s ON s."libraryId" = l."id"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]LibraryCountStats)
	for rows.Next() {
		var id string
		var stats LibraryCountStats
		if err := rows.Scan(&id, &stats.ComicCount, &stats.ShelfCount); err != nil {
			return nil, err
		}
		result[id] = stats
	}
	return result, rows.Err()
}

// GetAccessibleLibrariesWithCount returns all libraries the user can access,
// enriched with physical and logical counts.
func GetAccessibleLibrariesWithCount(userID string) ([]AccessibleLibrary, error) {
	ids, err := GetUserAccessibleLibraryIDs(userID)
	if err != nil {
		return nil, err
	}

	if len(ids) == 0 {
		return []AccessibleLibrary{}, nil
	}

	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	in := strings.Join(placeholders, ",")

	manageable, err := GetUserManageableLibraryIDs(userID)
	if err != nil {
		return nil, err
	}

	if cached, ok, cacheErr := ensureLibraryCountCacheFresh(ids); cacheErr == nil && ok {
		rows, err := db.Query(`SELECT l."id", l."name", l."type", COALESCE(l."seriesEnabled", 0), COALESCE(l."seriesDepth", 1), COALESCE(l."editionMergeScope", 'directory'), l."enabled", COALESCE(l."defaultAccess", 'private')
			FROM "Library" l
			WHERE l."id" IN (`+in+`) ORDER BY l."sortOrder", l."name"`, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var result []AccessibleLibrary
		for rows.Next() {
			var lib AccessibleLibrary
			if err := rows.Scan(&lib.ID, &lib.Name, &lib.Type, &lib.SeriesEnabled, &lib.SeriesDepth, &lib.EditionMergeScope, &lib.Enabled, &lib.DefaultAccess); err != nil {
				return nil, err
			}
			if stats, exists := cached[lib.ID]; exists {
				lib.ComicCount = stats.ComicCount
				lib.ShelfCount = stats.ShelfCount
			}
			lib.SeriesEnabled, lib.SeriesDepth = normalizeLibrarySeriesConfig(lib.Type, lib.SeriesEnabled, lib.SeriesDepth)
			lib.EditionMergeScope = NormalizeEditionMergeScope(lib.EditionMergeScope)
			lib.CanManage = manageable[lib.ID]
			result = append(result, lib)
		}
		if result == nil {
			return []AccessibleLibrary{}, nil
		}
		return result, rows.Err()
	}

	rows, err := db.Query(libraryCountsCTESQL()+` SELECT l."id", l."name", l."type", COALESCE(l."seriesEnabled", 0), COALESCE(l."seriesDepth", 1), COALESCE(l."editionMergeScope", 'directory'), l."enabled", COALESCE(l."defaultAccess", 'private'),
        COALESCE(c.n, 0), COALESCE(c.n, 0) - COALESCE(s.n, 0)
        FROM "Library" l LEFT JOIN counts c ON c."libraryId" = l."id"
        LEFT JOIN savings s ON s."libraryId" = l."id"
        WHERE l."id" IN (`+in+`) ORDER BY l."sortOrder", l."name"`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []AccessibleLibrary
	for rows.Next() {
		var lib AccessibleLibrary
		if err := rows.Scan(&lib.ID, &lib.Name, &lib.Type, &lib.SeriesEnabled, &lib.SeriesDepth, &lib.EditionMergeScope, &lib.Enabled, &lib.DefaultAccess, &lib.ComicCount, &lib.ShelfCount); err != nil {
			return nil, err
		}
		lib.SeriesEnabled, lib.SeriesDepth = normalizeLibrarySeriesConfig(lib.Type, lib.SeriesEnabled, lib.SeriesDepth)
		lib.EditionMergeScope = NormalizeEditionMergeScope(lib.EditionMergeScope)
		lib.CanManage = manageable[lib.ID]
		result = append(result, lib)
	}
	if result == nil {
		return []AccessibleLibrary{}, nil
	}
	return result, rows.Err()
}

// GetUserManageableLibraryIDs resolves enabled-library management grants once,
// including administrator, direct and inherited group permissions.
func GetUserManageableLibraryIDs(userID string) (map[string]bool, error) {
	rows, err := db.Query(`SELECT l."id" FROM "Library" l WHERE l."enabled" = 1 AND (
        EXISTS (SELECT 1 FROM "User" u WHERE u."id" = ? AND u."role" = 'admin')
        OR EXISTS (SELECT 1 FROM "UserLibraryAccess" a WHERE a."libraryId" = l."id" AND a."userId" = ? AND a."canManage" = 1)
        OR EXISTS (SELECT 1 FROM "GroupLibraryAccess" a JOIN "UserGroupMember" m ON m."groupId" = a."groupId"
            WHERE a."libraryId" = l."id" AND m."userId" = ? AND a."canManage" = 1)
    )`, userID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result[id] = true
	}
	return result, rows.Err()
}
