package handler

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/config"
	"github.com/nowen-reader/nowen-reader/internal/middleware"
	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/service"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

type optionalSeriesDepth struct {
	Set   bool
	Valid bool
	Value int
	Err   string
}

func (o *optionalSeriesDepth) UnmarshalJSON(data []byte) error {
	o.Set = true
	trimmed := bytes.TrimSpace(data)
	const invalidMsg = "seriesDepth must be an integer between 1 and 8"
	if bytes.Equal(trimmed, []byte("null")) || len(trimmed) == 0 {
		o.Err = invalidMsg
		return nil
	}
	if trimmed[0] == '"' || trimmed[0] == '{' || trimmed[0] == '[' ||
		bytes.Equal(trimmed, []byte("true")) || bytes.Equal(trimmed, []byte("false")) {
		o.Err = invalidMsg
		return nil
	}
	if bytes.ContainsAny(trimmed, ".eE") {
		o.Err = invalidMsg
		return nil
	}
	val, err := strconv.Atoi(string(trimmed))
	if err != nil || val < store.MinLibrarySeriesDepth || val > store.MaxLibrarySeriesDepth {
		o.Err = invalidMsg
		return nil
	}
	o.Valid = true
	o.Value = val
	return nil
}

// LibraryHandler handles library management API endpoints.
type LibraryHandler struct{}

// NewLibraryHandler creates a new LibraryHandler.
func NewLibraryHandler() *LibraryHandler {
	return &LibraryHandler{}
}

// ============================================================
// GET /api/admin/libraries — List all libraries
// ============================================================

func (h *LibraryHandler) ListLibraries(c *gin.Context) {
	_ = service.EnsureComicSeriesFresh()
	libraries, err := store.GetAllLibraries()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch libraries"})
		return
	}

	counts, _ := store.GetAllLibraryCounts()

	// Add physical comic count and logical shelf/work count for each library
	type libraryWithCount struct {
		model.Library
		ComicCount int `json:"comicCount"`
		ShelfCount int `json:"shelfCount"`
	}

	result := make([]libraryWithCount, len(libraries))
	for i, lib := range libraries {
		stat := counts[lib.ID]
		result[i] = libraryWithCount{
			Library:    lib,
			ComicCount: stat.ComicCount,
			ShelfCount: stat.ShelfCount,
		}
	}

	c.JSON(http.StatusOK, gin.H{"libraries": result})
}

// ============================================================
// POST /api/admin/libraries — Create library
// ============================================================

func (h *LibraryHandler) CreateLibrary(c *gin.Context) {
	var req struct {
		Name              string              `json:"name" binding:"required"`
		Type              string              `json:"type" binding:"required"`
		SeriesEnabled     *bool               `json:"seriesEnabled"`
		SeriesDepth       optionalSeriesDepth `json:"seriesDepth"`
		EditionMergeScope *string             `json:"editionMergeScope"`
		RootPath          string              `json:"rootPath"`
		RootPaths         []string            `json:"rootPaths"`
		Enabled           *bool               `json:"enabled"`
		SortOrder         *int                `json:"sortOrder"`
		DefaultAccess     *string             `json:"defaultAccess"`
		ScanEnabled       *bool               `json:"scanEnabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	// Validate type
	if req.Type != "comic" && req.Type != "novel" && req.Type != "mixed" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Type must be comic, novel, or mixed"})
		return
	}

	seriesEnabled := req.Type == "comic"
	if req.Type == "novel" && req.SeriesEnabled != nil {
		seriesEnabled = *req.SeriesEnabled
	}

	seriesDepth := store.DefaultLibrarySeriesDepth
	if req.SeriesDepth.Set {
		if !req.SeriesDepth.Valid {
			c.JSON(http.StatusBadRequest, gin.H{"error": req.SeriesDepth.Err})
			return
		}
		seriesDepth = req.SeriesDepth.Value
	}
	if req.Type == "novel" && !seriesEnabled && seriesDepth != store.DefaultLibrarySeriesDepth {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Novel libraries only support seriesDepth = 1"})
		return
	}

	editionMergeScope := store.EditionMergeScopeDirectory
	if req.EditionMergeScope != nil {
		if !store.IsValidEditionMergeScope(*req.EditionMergeScope) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "editionMergeScope must be directory, library, or global"})
			return
		}
		editionMergeScope = strings.TrimSpace(*req.EditionMergeScope)
	}

	// 处理 rootPaths：优先使用 rootPaths，如果都没有则报错
	rootPath := strings.TrimSpace(req.RootPath)
	allPaths := req.RootPaths
	if rootPath == "" && len(allPaths) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "rootPath or rootPaths is required"})
		return
	}
	if rootPath == "" && len(allPaths) > 0 {
		rootPath = strings.TrimSpace(allPaths[0])
	}
	// 确保主路径在 rootPaths 列表中
	if len(allPaths) == 0 {
		allPaths = []string{rootPath}
	} else {
		found := false
		for _, p := range allPaths {
			if strings.TrimSpace(p) == rootPath {
				found = true
				break
			}
		}
		if !found {
			allPaths = append([]string{rootPath}, allPaths...)
		}
	}

	// 验证路径：去空、去重、检查重叠
	allPaths = validateAndCleanRootPaths(allPaths)
	if len(allPaths) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "All root paths are empty"})
		return
	}
	rootPath = allPaths[0]
	conflicts, err := service.ValidateLibraryRootUniqueness("", allPaths)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to validate library paths"})
		return
	}
	if len(conflicts) > 0 {
		c.JSON(http.StatusConflict, gin.H{
			"error":     "A root path is already assigned to another library",
			"conflicts": conflicts,
		})
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}

	defaultAccess := "private"
	if req.DefaultAccess != nil && (*req.DefaultAccess == "public" || *req.DefaultAccess == "private") {
		defaultAccess = *req.DefaultAccess
	}

	scanEnabled := true
	if req.ScanEnabled != nil {
		scanEnabled = *req.ScanEnabled
	}

	lib := &model.Library{
		Name:              req.Name,
		Type:              req.Type,
		SeriesEnabled:     seriesEnabled,
		SeriesDepth:       seriesDepth,
		EditionMergeScope: editionMergeScope,
		RootPath:          rootPath,
		RootPaths:         allPaths,
		Enabled:           enabled,
		SortOrder:         sortOrder,
		DefaultAccess:     defaultAccess,
		ScanEnabled:       scanEnabled,
	}

	if err := store.CreateLibrary(lib); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create library"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"library": lib})
}

// ============================================================
// PUT /api/admin/libraries/:id — Update library
// ============================================================

func (h *LibraryHandler) UpdateLibrary(c *gin.Context) {
	id := c.Param("id")

	existing, err := store.GetLibraryByID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch library"})
		return
	}
	if existing == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Library not found"})
		return
	}

	var req struct {
		Name                   *string             `json:"name"`
		Type                   *string             `json:"type"`
		SeriesEnabled          *bool               `json:"seriesEnabled"`
		SeriesDepth            optionalSeriesDepth `json:"seriesDepth"`
		EditionMergeScope      *string             `json:"editionMergeScope"`
		ExpectedSourceRevision *string             `json:"expectedSourceRevision"`
		RootPath               *string             `json:"rootPath"`
		RootPaths              []string            `json:"rootPaths"`
		Enabled                *bool               `json:"enabled"`
		SortOrder              *int                `json:"sortOrder"`
		DefaultAccess          *string             `json:"defaultAccess"`
		ScanEnabled            *bool               `json:"scanEnabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	if req.SeriesDepth.Set && !req.SeriesDepth.Valid {
		c.JSON(http.StatusBadRequest, gin.H{"error": req.SeriesDepth.Err})
		return
	}
	if req.EditionMergeScope != nil && !store.IsValidEditionMergeScope(*req.EditionMergeScope) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "editionMergeScope must be directory, library, or global"})
		return
	}

	previousDepth := store.NormalizeSeriesDepth(existing.SeriesDepth)
	previousType := existing.Type
	previousSeriesEnabled := store.LibrarySupportsSeries(existing.Type, existing.SeriesEnabled)

	if req.Name != nil {
		existing.Name = *req.Name
	}
	if req.Type != nil {
		if *req.Type != "comic" && *req.Type != "novel" && *req.Type != "mixed" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Type must be comic, novel, or mixed"})
			return
		}
		existing.Type = *req.Type
	}
	if existing.Type == "comic" {
		existing.SeriesEnabled = true
	} else if existing.Type == "novel" {
		if req.SeriesEnabled != nil {
			existing.SeriesEnabled = *req.SeriesEnabled
		} else if previousType != "novel" {
			existing.SeriesEnabled = false
		}
	} else {
		existing.SeriesEnabled = false
	}
	if req.SeriesDepth.Set {
		existing.SeriesDepth = req.SeriesDepth.Value
	} else if !store.LibrarySupportsSeries(existing.Type, existing.SeriesEnabled) {
		existing.SeriesDepth = store.DefaultLibrarySeriesDepth
	}
	if req.EditionMergeScope != nil {
		existing.EditionMergeScope = strings.TrimSpace(*req.EditionMergeScope)
	}
	if existing.Type == "novel" && !existing.SeriesEnabled && existing.SeriesDepth != store.DefaultLibrarySeriesDepth {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Novel libraries only support seriesDepth = 1"})
		return
	}
	if req.RootPath != nil {
		cleanedRoot := strings.TrimSpace(*req.RootPath)
		if cleanedRoot == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "rootPath cannot be empty"})
			return
		}
		cleanedRoot = filepath.Clean(cleanedRoot)
		existing.RootPath = cleanedRoot
		if req.RootPaths == nil {
			paths := append([]string(nil), existing.RootPaths...)
			if len(paths) == 0 {
				paths = []string{cleanedRoot}
			} else {
				paths[0] = cleanedRoot
			}
			existing.RootPaths = validateAndCleanRootPaths(paths)
		}
	}
	if req.RootPaths != nil {
		// 验证路径：去空、去重、检查重叠
		cleanedPaths := validateAndCleanRootPaths(req.RootPaths)
		if len(cleanedPaths) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "rootPaths must contain at least one path"})
			return
		}
		existing.RootPaths = cleanedPaths
		if len(cleanedPaths) > 0 {
			existing.RootPath = cleanedPaths[0]
		}
	}
	if req.RootPath != nil || req.RootPaths != nil {
		paths := existing.RootPaths
		if len(paths) == 0 {
			paths = []string{existing.RootPath}
		}
		conflicts, validateErr := service.ValidateLibraryRootUniqueness(id, paths)
		if validateErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to validate library paths"})
			return
		}
		if len(conflicts) > 0 {
			c.JSON(http.StatusConflict, gin.H{
				"error":     "A root path is already assigned to another library",
				"conflicts": conflicts,
			})
			return
		}
	}
	if req.Enabled != nil {
		existing.Enabled = *req.Enabled
	}
	if req.SortOrder != nil {
		existing.SortOrder = *req.SortOrder
	}
	if req.DefaultAccess != nil && (*req.DefaultAccess == "public" || *req.DefaultAccess == "private") {
		existing.DefaultAccess = *req.DefaultAccess
	}
	if req.ScanEnabled != nil {
		existing.ScanEnabled = *req.ScanEnabled
	}

	nextSeriesEnabled := store.LibrarySupportsSeries(existing.Type, existing.SeriesEnabled)
	if nextSeriesEnabled && (existing.SeriesDepth != previousDepth || existing.Type != previousType || !previousSeriesEnabled) {
		expectedRev := ""
		if req.ExpectedSourceRevision != nil {
			expectedRev = strings.TrimSpace(*req.ExpectedSourceRevision)
		}
		res, applyErr := service.ApplyLibrarySeriesDepthUpdate(existing, expectedRev, getUserID(c))
		if applyErr != nil {
			var conflictErr *store.SeriesLayoutConflictError
			if errors.As(applyErr, &conflictErr) {
				writeSeriesLayoutConflictResponse(c, conflictErr)
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to apply library series depth update"})
			return
		}
		if req.RootPath != nil || req.RootPaths != nil {
			service.InvalidateAllCaches()
		}
		c.JSON(http.StatusOK, gin.H{
			"library":  res.Library,
			"snapshot": res.Snapshot,
		})
		return
	}

	if err := store.UpdateLibrary(existing); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update library"})
		return
	}

	if previousSeriesEnabled && !nextSeriesEnabled {
		_ = service.RebuildComicSeriesForLibrary(existing.ID)
	}

	// 路径变更后清理服务端缓存，防止 readerPool/pageListCache 指向旧路径
	if req.RootPath != nil || req.RootPaths != nil {
		service.InvalidateAllCaches()
	}

	c.JSON(http.StatusOK, gin.H{"library": existing})
}

// ============================================================
// DELETE /api/admin/libraries/:id — Delete library and its indexed contents/cache
// ============================================================

func (h *LibraryHandler) DeleteLibrary(c *gin.Context) {
	id := c.Param("id")

	existing, err := store.GetLibraryByID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch library"})
		return
	}
	if existing == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Library not found"})
		return
	}

	comicIDs, err := store.GetComicIDsByLibraryID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch library contents"})
		return
	}

	ids := make([]string, 0, len(comicIDs))
	for comicID := range comicIDs {
		ids = append(ids, comicID)
	}

	thumbnailCacheDeleted, pageCacheDeleted := cleanupLibraryContentCaches(comicIDs)

	deletedContents := int64(0)
	if len(ids) > 0 {
		deletedContents, err = store.BatchDeleteComics(ids)
		if err != nil {
			log.Printf("[library] Failed to delete contents for library %s: %v", id, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete library contents"})
			return
		}
	}

	if err := store.DeleteLibrary(id); err != nil {
		log.Printf("[library] Failed to delete library %s: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete library"})
		return
	}

	// 清理服务端内存缓存（readerPool + pageListCache）
	service.InvalidateAllCaches()

	c.JSON(http.StatusOK, gin.H{
		"success":               true,
		"libraryId":             existing.ID,
		"libraryName":           existing.Name,
		"deletedContents":       deletedContents,
		"thumbnailCacheDeleted": thumbnailCacheDeleted,
		"pageCacheDeleted":      pageCacheDeleted,
		"deleteSourceFiles":     false,
	})
}

// ============================================================
// GET /api/libraries/accessible — List libraries the current user can access
// ============================================================

func (h *LibraryHandler) ListAccessibleLibraries(c *gin.Context) {
	uid := getUserID(c)
	if uid == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Login required"})
		return
	}

	_ = service.EnsureComicSeriesFresh()
	queryStarted := time.Now()
	libraries, err := store.GetAccessibleLibrariesWithCount(uid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch accessible libraries"})
		return
	}

	recordLibraryQuery(c, "libraries", queryStarted, len(libraries), len(libraries))
	c.JSON(http.StatusOK, gin.H{"libraries": libraries})
}

func cleanupLibraryContentCaches(comicIDs map[string]struct{}) (thumbnailDeleted int, pageDeleted int) {
	if len(comicIDs) == 0 {
		return 0, 0
	}

	pagesDir := config.GetPagesCacheDir()

	for comicID := range comicIDs {
		if archive.ClearThumbnailCacheCount(comicID) > 0 {
			thumbnailDeleted++
		}

		if pageCachePath, ok := safeCachePath(pagesDir, comicID); ok {
			if _, err := os.Stat(pageCachePath); err == nil {
				if err := os.RemoveAll(pageCachePath); err == nil {
					pageDeleted++
				}
			}
		}
	}

	return thumbnailDeleted, pageDeleted
}

func safeCachePath(root string, name string) (string, bool) {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(name) == "" {
		return "", false
	}
	candidate := filepath.Join(root, filepath.Clean(name))
	rel, err := filepath.Rel(root, candidate)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", false
	}
	return candidate, true
}

// ============================================================
// POST /api/admin/libraries/:id/scan — Scan library
// ============================================================

func (h *LibraryHandler) ScanLibrary(c *gin.Context) {
	id := c.Param("id")
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}
	existing, err := store.GetLibraryByID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch library"})
		return
	}
	if existing == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Library not found"})
		return
	}
	canManage, permissionErr := store.UserCanManageLibrary(user.ID, id)
	if permissionErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check library permission"})
		return
	}
	if !canManage {
		c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden: no manage permission for this library"})
		return
	}

	added, removed, err := service.SyncLibraryByID(id)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	lib, _ := store.GetLibraryByID(id)
	c.JSON(http.StatusOK, gin.H{"added": added, "removed": removed, "library": lib})
}

// OwnershipPreview reports rows that resolve to the same physical file or are
// assigned to a parent library instead of the deepest matching root.
func (h *LibraryHandler) OwnershipPreview(c *gin.Context) {
	preview, err := service.PreviewLibraryOwnership()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to inspect library ownership: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *LibraryHandler) ReconcileOwnership(c *gin.Context) {
	var req struct {
		Confirm    bool              `json:"confirm"`
		RootOwners map[string]string `json:"rootOwners"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !req.Confirm {
		c.JSON(http.StatusBadRequest, gin.H{"error": "confirm=true is required"})
		return
	}
	result, err := service.ReconcileLibraryOwnership(req.RootOwners)
	if err != nil {
		status := http.StatusInternalServerError
		if result != nil && result.Blocked > 0 {
			status = http.StatusConflict
		}
		c.JSON(status, gin.H{"error": err.Error(), "result": result})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "result": result})
}

// ============================================================
// POST /api/admin/libraries/:id/delete-preview — Dry-run delete preview
// ============================================================

func (h *LibraryHandler) DeletePreview(c *gin.Context) {
	id := c.Param("id")

	existing, err := store.GetLibraryByID(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch library"})
		return
	}
	if existing == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Library not found"})
		return
	}

	comicCount, novelCount, contentCount, err := store.GetLibraryContentCounts(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to compute library content counts"})
		return
	}

	thumbnailCacheCount := 0
	pageCacheCount := 0

	if comicCount > 0 {
		ids, err := store.GetComicIDsByLibraryID(id)
		if err == nil {
			pagesDir := config.GetPagesCacheDir()

			for comicID := range ids {
				if archive.HasThumbnailCache(comicID) {
					thumbnailCacheCount++
				}
				if pageCachePath, ok := safeCachePath(pagesDir, comicID); ok {
					if _, err := os.Stat(pageCachePath); err == nil {
						pageCacheCount++
					}
				}
			}
		}
	}

	warnings := []string{}
	if comicCount > 0 {
		warnings = append(warnings, "删除将同时清理该书库下的所有内容索引与阅读记录")
	}

	resp := gin.H{
		"libraryId":               existing.ID,
		"libraryName":             existing.Name,
		"isDefaultLibrary":        strings.EqualFold(existing.ID, "default"),
		"comicCount":              comicCount,
		"novelCount":              novelCount,
		"contentCount":            contentCount,
		"thumbnailCacheCount":     thumbnailCacheCount,
		"pageCacheCount":          pageCacheCount,
		"estimatedCacheSizeBytes": 0,
		"deleteSourceFiles":       false,
		"willDelete": []string{
			"library record",
			"comic records",
			"comic tag relations",
			"comic category relations",
			"reading states",
			"reading sessions",
			"group items",
			"thumbnail cache",
			"page cache",
		},
		"willKeep": []string{
			"source files",
			"source folders",
			"user accounts",
			"site config",
			"AI config",
		},
		"warnings": warnings,
	}

	c.JSON(http.StatusOK, resp)
}

// ============================================================
// GET /api/admin/users/:id/library-access — Get user library access
// ============================================================

func (h *LibraryHandler) GetUserLibraryAccess(c *gin.Context) {
	userID := c.Param("id")

	// Verify user exists
	user, err := store.GetUserByID(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user"})
		return
	}
	if user == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	accesses, err := store.GetUserLibraryAccess(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch library access"})
		return
	}

	// Get all libraries for context
	libraries, err := store.GetAllLibraries()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch libraries"})
		return
	}

	// Build access map
	accessMap := make(map[string]model.UserLibraryAccess)
	for _, access := range accesses {
		accessMap[access.LibraryID] = access
	}

	// Collect inherited group permissions so the UI can explain the effective result.
	type permissionSource struct {
		Type        string `json:"type"`
		ID          string `json:"id,omitempty"`
		Name        string `json:"name"`
		CanView     bool   `json:"canView"`
		CanDownload bool   `json:"canDownload"`
		CanManage   bool   `json:"canManage"`
	}
	groupSources := make(map[string][]permissionSource)
	groups, err := store.GetUserGroups(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user groups"})
		return
	}
	for _, group := range groups {
		groupAccess, accessErr := store.GetGroupLibraryAccess(group.ID)
		if accessErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch group library access"})
			return
		}
		for _, access := range groupAccess {
			if !access.CanView && !access.CanDownload && !access.CanManage {
				continue
			}
			groupSources[access.LibraryID] = append(groupSources[access.LibraryID], permissionSource{
				Type:        "group",
				ID:          group.ID,
				Name:        group.Name,
				CanView:     access.CanView,
				CanDownload: access.CanDownload,
				CanManage:   access.CanManage,
			})
		}
	}

	// Build result with all libraries
	type libraryAccess struct {
		model.Library
		CanView              bool               `json:"canView"`
		CanDownload          bool               `json:"canDownload"`
		CanManage            bool               `json:"canManage"`
		EffectiveCanView     bool               `json:"effectiveCanView"`
		EffectiveCanDownload bool               `json:"effectiveCanDownload"`
		EffectiveCanManage   bool               `json:"effectiveCanManage"`
		PermissionSources    []permissionSource `json:"permissionSources"`
	}

	result := make([]libraryAccess, len(libraries))
	for i, lib := range libraries {
		access := accessMap[lib.ID]
		sources := make([]permissionSource, 0, len(groupSources[lib.ID])+2)
		effectiveView := access.CanView
		effectiveDownload := access.CanDownload
		effectiveManage := access.CanManage
		if access.CanView || access.CanDownload || access.CanManage {
			sources = append(sources, permissionSource{
				Type: "direct", ID: userID, Name: "用户直接授权",
				CanView: access.CanView, CanDownload: access.CanDownload, CanManage: access.CanManage,
			})
		}
		if lib.DefaultAccess == "public" {
			effectiveView = true
			sources = append(sources, permissionSource{Type: "public", Name: "公开书库", CanView: true})
		}
		for _, source := range groupSources[lib.ID] {
			effectiveView = effectiveView || source.CanView
			effectiveDownload = effectiveDownload || source.CanDownload
			effectiveManage = effectiveManage || source.CanManage
			sources = append(sources, source)
		}
		if user.Role == "admin" && lib.Enabled {
			effectiveView, effectiveDownload, effectiveManage = true, true, true
			sources = []permissionSource{{
				Type: "admin", ID: userID, Name: "管理员身份",
				CanView: true, CanDownload: true, CanManage: true,
			}}
		}
		if !lib.Enabled {
			effectiveView, effectiveDownload, effectiveManage = false, false, false
		}
		result[i] = libraryAccess{
			Library:              lib,
			CanView:              access.CanView,
			CanDownload:          access.CanDownload,
			CanManage:            access.CanManage,
			EffectiveCanView:     effectiveView,
			EffectiveCanDownload: effectiveDownload,
			EffectiveCanManage:   effectiveManage,
			PermissionSources:    sources,
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"userId":    userID,
		"libraries": result,
	})
}

// ============================================================
// PUT /api/admin/users/:id/library-access — Set user library access
// ============================================================

func (h *LibraryHandler) SetUserLibraryAccess(c *gin.Context) {
	userID := c.Param("id")

	// Verify user exists
	user, err := store.GetUserByID(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch user"})
		return
	}
	if user == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	// Prevent modifying admin's access
	if user.Role == "admin" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot modify admin library access"})
		return
	}

	var req struct {
		LibraryIDs    []string                 `json:"libraryIds"`
		LibraryAccess []store.LibraryAccessReq `json:"libraryAccess"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	// 兼容旧版前端：如果只传了 libraryIds 字符串数组，转换成 LibraryAccessReq
	if len(req.LibraryAccess) == 0 && len(req.LibraryIDs) > 0 {
		for _, id := range req.LibraryIDs {
			req.LibraryAccess = append(req.LibraryAccess, store.LibraryAccessReq{
				LibraryID:   id,
				CanView:     true,
				CanDownload: false,
				CanManage:   false,
			})
		}
	}

	if err := store.SetUserLibraryAccess(userID, req.LibraryAccess); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update library access"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

// validateAndCleanRootPaths 验证并清理根目录路径列表：
// 1. 去除空白路径
// 2. 去除重复路径
// 3. 检查路径重叠（一个路径是另一个的子目录）
func validateAndCleanRootPaths(paths []string) []string {
	// 清理并去空
	cleaned := make([]string, 0, len(paths))
	seen := make(map[string]bool)
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if seen[p] {
			continue
		}
		seen[p] = true
		cleaned = append(cleaned, p)
	}

	// 检查路径重叠
	for i := 0; i < len(cleaned); i++ {
		for j := i + 1; j < len(cleaned); j++ {
			a, b := cleaned[i], cleaned[j]
			// 确保 a 是较短的路径
			if len(a) > len(b) {
				a, b = b, a
			}
			// 检查 b 是否以 a + "/" 开头（即 b 是 a 的子目录）
			if strings.HasPrefix(b, a+"/") {
				// 移除较长的路径（子目录）
				cleaned = append(cleaned[:j], cleaned[j+1:]...)
				j--
			}
		}
	}

	return cleaned
}
