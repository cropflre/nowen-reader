package handler

import (
	"crypto/sha256"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/config"
	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/service"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

const (
	opdsDefaultPageSize = 100
	opdsMaxPageSize     = 500
	opdsPSEMaxWidth     = 4096
)

type OPDSHandler struct{}

func NewOPDSHandler() *OPDSHandler {
	return &OPDSHandler{}
}

func getBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	host := c.Request.Host
	prefix := config.BasePath()

	if config.TrustProxyHeaders() {
		if forwardedProto := strings.ToLower(firstForwardedValue(c.GetHeader("X-Forwarded-Proto"))); forwardedProto == "http" || forwardedProto == "https" {
			scheme = forwardedProto
		}
		if forwardedHost := firstForwardedValue(c.GetHeader("X-Forwarded-Host")); forwardedHost != "" {
			host = forwardedHost
		}
		if prefix == "" || prefix == "/" {
			if fwdPrefix := c.GetHeader("X-Forwarded-Prefix"); fwdPrefix != "" {
				if norm, err := config.NormalizeBasePath(fwdPrefix); err == nil {
					prefix = norm
				} else {
					prefix = ""
				}
			} else {
				prefix = ""
			}
		}
	}

	return fmt.Sprintf("%s://%s%s", scheme, host, prefix)
}

func firstForwardedValue(value string) string {
	if index := strings.Index(value, ","); index >= 0 {
		value = value[:index]
	}
	return strings.TrimSpace(value)
}

// GET /api/opds
func (h *OPDSHandler) Root(c *gin.Context) {
	setOPDSPrivateResponseHeaders(c)
	xml := service.GenerateRootCatalog(getBaseURL(c))
	c.Data(http.StatusOK, service.OPDSNavigationMIME, []byte(xml))
}

// GET /api/opds/search.xml
func (h *OPDSHandler) SearchDescription(c *gin.Context) {
	setOPDSPrivateResponseHeaders(c)
	xml := service.GenerateOpenSearchDescription(getBaseURL(c))
	c.Data(http.StatusOK, service.OpenSearchMIME, []byte(xml))
}

// GET /api/opds/all
func (h *OPDSHandler) All(c *gin.Context) {
	h.renderAcquisitionFeed(c, "All Comics", store.OPDSQueryOptions{Sort: store.OPDSSortTitle})
}

// GET /api/opds/recent
func (h *OPDSHandler) Recent(c *gin.Context) {
	h.renderAcquisitionFeed(c, "Recently Added", store.OPDSQueryOptions{Sort: store.OPDSSortRecent})
}

// GET /api/opds/favorites
func (h *OPDSHandler) Favorites(c *gin.Context) {
	h.renderAcquisitionFeed(c, "Favorites", store.OPDSQueryOptions{
		UserID:        getOPDSUserID(c),
		FavoritesOnly: true,
		Sort:          store.OPDSSortTitle,
	})
}

// GET /api/opds/collections
func (h *OPDSHandler) Collections(c *gin.Context) {
	if err := service.EnsureComicSeriesFresh(); err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to refresh comic series"))
		return
	}
	libraryIDs, err := store.GetUserDownloadableLibraryIDs(getOPDSUserID(c))
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to resolve library access"))
		return
	}
	page, pageSize := parseOPDSPagination(c)
	rows, total, err := store.GetOPDSCollections(store.OPDSCollectionQueryOptions{
		LibraryIDs: libraryIDs,
		Limit:      pageSize,
		Offset:     (page - 1) * pageSize,
	})
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to get comic collections"))
		return
	}

	baseURL := getBaseURL(c)
	xml := service.GenerateCollectionNavigationFeed(service.OPDSCollectionFeedOptions{
		BaseURL:     baseURL,
		Title:       "Collections",
		FeedID:      opdsFeedID(baseURL, c),
		Collections: toOPDSCollections(rows),
		Pagination:  buildOPDSPagination(c, page, pageSize, total),
	})
	setOPDSPrivateResponseHeaders(c)
	c.Data(http.StatusOK, service.OPDSNavigationMIME, []byte(xml))
}

// GET /api/opds/collections/:id
func (h *OPDSHandler) CollectionDetail(c *gin.Context) {
	collectionID, err := strconv.Atoi(c.Param("id"))
	if err != nil || collectionID <= 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic collection not found"})
		return
	}
	collection, libraryIDs, ok := getAccessibleOPDSCollection(c, collectionID)
	if !ok {
		return
	}
	page, pageSize := parseOPDSPagination(c)
	rows, total, err := store.GetOPDSComics(store.OPDSQueryOptions{
		LibraryIDs:   libraryIDs,
		UserID:       getOPDSUserID(c),
		CollectionID: collection.ID,
		Limit:        pageSize,
		Offset:       (page - 1) * pageSize,
	})
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to get collection comics"))
		return
	}

	baseURL := getBaseURL(c)
	xml := service.GenerateAcquisitionFeed(service.OPDSAcquisitionFeedOptions{
		BaseURL:    baseURL,
		Title:      collection.Title,
		FeedID:     opdsFeedID(baseURL, c),
		Comics:     toOPDSCollectionComics(rows),
		Pagination: buildOPDSPagination(c, page, pageSize, total),
	})
	setOPDSPrivateResponseHeaders(c)
	c.Data(http.StatusOK, service.OPDSAcquisitionMIME, []byte(xml))
}

// GET /api/opds/collections/:id/cover
func (h *OPDSHandler) CollectionCover(c *gin.Context) {
	collectionID, err := strconv.Atoi(c.Param("id"))
	if err != nil || collectionID <= 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic collection not found"})
		return
	}
	collection, _, ok := getAccessibleOPDSCollection(c, collectionID)
	if !ok {
		return
	}
	if strings.TrimSpace(collection.CoverURL) != "" {
		if cachePath, _, ok := archive.ResolveGroupCoverCachePath(collection.ID); ok && renderCachedOPDSCover(c, cachePath) {
			return
		}
		rawCoverURL := strings.TrimSpace(collection.CoverURL)
		switch {
		case strings.HasPrefix(rawCoverURL, "data:image/"):
			if service.CacheGroupCoverDataURL(collection.ID, rawCoverURL) == nil {
				if cachePath, _, ok := archive.ResolveGroupCoverCachePath(collection.ID); ok && renderCachedOPDSCover(c, cachePath) {
					return
				}
			}
		case strings.HasPrefix(rawCoverURL, "http://") || strings.HasPrefix(rawCoverURL, "https://"):
			go service.DownloadGroupCover(collection.ID, rawCoverURL)
		}
	}
	h.renderCover(c, collection.CoverComicID)
}

// GET /api/opds/series
func (h *OPDSHandler) Series(c *gin.Context) {
	if err := service.EnsureComicSeriesFresh(); err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to refresh comic series"))
		return
	}
	libraryIDs, err := store.GetUserDownloadableLibraryIDs(getOPDSUserID(c))
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to resolve library access"))
		return
	}
	page, pageSize := parseOPDSPagination(c)
	rows, total, err := store.GetOPDSSeries(store.OPDSSeriesQueryOptions{
		LibraryIDs: libraryIDs,
		Limit:      pageSize,
		Offset:     (page - 1) * pageSize,
	})
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to get comic series"))
		return
	}

	baseURL := getBaseURL(c)
	xml := service.GenerateSeriesNavigationFeed(service.OPDSSeriesFeedOptions{
		BaseURL:    baseURL,
		Title:      "Directory Works",
		FeedID:     opdsFeedID(baseURL, c),
		Series:     toOPDSSeries(rows),
		Pagination: buildOPDSPagination(c, page, pageSize, total),
	})
	setOPDSPrivateResponseHeaders(c)
	c.Data(http.StatusOK, service.OPDSNavigationMIME, []byte(xml))
}

// GET /api/opds/series/:id
func (h *OPDSHandler) SeriesDetail(c *gin.Context) {
	series, libraryIDs, ok := getAccessibleOPDSSeries(c, c.Param("id"))
	if !ok {
		return
	}
	page, pageSize := parseOPDSPagination(c)
	rows, total, err := store.GetOPDSComics(store.OPDSQueryOptions{
		LibraryIDs: libraryIDs,
		UserID:     getOPDSUserID(c),
		SeriesID:   series.ID,
		Limit:      pageSize,
		Offset:     (page - 1) * pageSize,
	})
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to get series comics"))
		return
	}

	baseURL := getBaseURL(c)
	xml := service.GenerateAcquisitionFeed(service.OPDSAcquisitionFeedOptions{
		BaseURL:    baseURL,
		Title:      series.Title,
		FeedID:     opdsFeedID(baseURL, c),
		Comics:     toOPDSSeriesComics(rows),
		Pagination: buildOPDSPagination(c, page, pageSize, total),
	})
	setOPDSPrivateResponseHeaders(c)
	c.Data(http.StatusOK, service.OPDSAcquisitionMIME, []byte(xml))
}

// GET /api/opds/series/:id/cover
func (h *OPDSHandler) SeriesCover(c *gin.Context) {
	series, _, ok := getAccessibleOPDSSeries(c, c.Param("id"))
	if !ok {
		return
	}
	if strings.TrimSpace(series.CoverURL) != "" {
		if cachePath, _, ok := archive.ResolveSeriesCoverCachePath(series.ID); ok && renderCachedOPDSCover(c, cachePath) {
			return
		}
		if rawCoverURL, err := store.GetSeriesStoredCoverURL(series.ID); err == nil &&
			(strings.HasPrefix(rawCoverURL, "http://") || strings.HasPrefix(rawCoverURL, "https://")) {
			go service.DownloadSeriesCover(series.ID, rawCoverURL)
		}
	}
	h.renderCover(c, series.CoverComicID)
}

// GET /api/opds/search?q=...
func (h *OPDSHandler) Search(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	if query == "" {
		c.Data(http.StatusBadRequest, "text/plain; charset=utf-8", []byte("q parameter required"))
		return
	}
	h.renderAcquisitionFeed(c, "Search: "+query, store.OPDSQueryOptions{
		Search: query,
		Sort:   store.OPDSSortTitle,
	})
}

func (h *OPDSHandler) renderAcquisitionFeed(c *gin.Context, title string, opts store.OPDSQueryOptions) {
	userID := getOPDSUserID(c)
	libraryIDs, err := store.GetUserDownloadableLibraryIDs(userID)
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to resolve library access"))
		return
	}

	page, pageSize := parseOPDSPagination(c)
	opts.LibraryIDs = libraryIDs
	opts.UserID = userID
	opts.Limit = pageSize
	opts.Offset = (page - 1) * pageSize
	rows, total, err := store.GetOPDSComics(opts)
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to get comics"))
		return
	}

	baseURL := getBaseURL(c)
	pagination := buildOPDSPagination(c, page, pageSize, total)
	xml := service.GenerateAcquisitionFeed(service.OPDSAcquisitionFeedOptions{
		BaseURL:    baseURL,
		Title:      title,
		FeedID:     opdsFeedID(baseURL, c),
		Comics:     toOPDSComics(rows),
		Pagination: pagination,
	})
	setOPDSPrivateResponseHeaders(c)
	c.Data(http.StatusOK, service.OPDSAcquisitionMIME, []byte(xml))
}

func parseOPDSPagination(c *gin.Context) (page, pageSize int) {
	page = 1
	pageSize = opdsDefaultPageSize
	if value, err := strconv.Atoi(c.Query("page")); err == nil && value > 0 {
		page = value
	}
	if value, err := strconv.Atoi(c.Query("pageSize")); err == nil && value > 0 {
		pageSize = value
	}
	if pageSize > opdsMaxPageSize {
		pageSize = opdsMaxPageSize
	}
	return page, pageSize
}

func buildOPDSPagination(c *gin.Context, page, pageSize, total int) service.OPDSPagination {
	lastPage := 1
	startIndex := 0
	if total > 0 {
		lastPage = (total + pageSize - 1) / pageSize
		startIndex = (page-1)*pageSize + 1
	}
	result := service.OPDSPagination{
		SelfHref:     opdsPageHref(c, page, pageSize),
		FirstHref:    opdsPageHref(c, 1, pageSize),
		LastHref:     opdsPageHref(c, lastPage, pageSize),
		TotalResults: total,
		ItemsPerPage: pageSize,
		StartIndex:   startIndex,
	}
	if page > 1 {
		result.PreviousHref = opdsPageHref(c, page-1, pageSize)
	}
	if page < lastPage {
		result.NextHref = opdsPageHref(c, page+1, pageSize)
	}
	return result
}

func opdsPageHref(c *gin.Context, page, pageSize int) string {
	query := cloneURLValues(c.Request.URL.Query())
	query.Set("page", strconv.Itoa(page))
	query.Set("pageSize", strconv.Itoa(pageSize))
	return (&url.URL{Path: c.Request.URL.Path, RawQuery: query.Encode()}).String()
}

func opdsFeedID(baseURL string, c *gin.Context) string {
	query := make(url.Values)
	if search := strings.TrimSpace(c.Query("q")); search != "" {
		query.Set("q", search)
	}
	feedURL := &url.URL{Path: c.Request.URL.Path, RawQuery: query.Encode()}
	return strings.TrimRight(baseURL, "/") + feedURL.String()
}

func cloneURLValues(values url.Values) url.Values {
	clone := make(url.Values, len(values))
	for key, entries := range values {
		clone[key] = append([]string(nil), entries...)
	}
	return clone
}

// GET /api/opds/cover/:id
func (h *OPDSHandler) Cover(c *gin.Context) {
	h.renderCover(c, c.Param("id"))
}

func (h *OPDSHandler) renderCover(c *gin.Context, comicID string) {
	comic, ok := getOPDSPublication(comicID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}
	if err := checkComicDownloadAccess(c, comic.ID); err != nil {
		return
	}
	thumbnail, mimeType, _, err := service.GetComicThumbnail(comic.ID)
	if err != nil || len(thumbnail) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Thumbnail unavailable"})
		return
	}
	sum := sha256.Sum256(thumbnail)
	etag := fmt.Sprintf(`"%x"`, sum[:12])
	c.Header("Cache-Control", "private, max-age=300, must-revalidate")
	c.Header("Vary", "Authorization, Cookie")
	c.Header("ETag", etag)
	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, mimeType, thumbnail)
}

func renderCachedOPDSCover(c *gin.Context, cachePath string) bool {
	data, err := os.ReadFile(cachePath)
	if err != nil || len(data) == 0 {
		return false
	}
	sum := sha256.Sum256(data)
	etag := fmt.Sprintf(`"%x"`, sum[:12])
	c.Header("Cache-Control", "private, max-age=300, must-revalidate")
	c.Header("Vary", "Authorization, Cookie")
	c.Header("ETag", etag)
	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return true
	}
	c.Data(http.StatusOK, http.DetectContentType(data), data)
	return true
}

// GET/HEAD /api/opds/download/:id
func (h *OPDSHandler) Download(c *gin.Context) {
	comic, ok := getOPDSPublication(c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}
	if err := checkComicDownloadAccess(c, comic.ID); err != nil {
		return
	}

	resolved, err := service.GlobalFileResolver.ResolveContentPath(comic.ID)
	if err != nil || resolved.AbsolutePath == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "File not found"})
		return
	}

	file, err := os.Open(resolved.AbsolutePath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "File not found"})
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.JSON(http.StatusNotFound, gin.H{"error": "File not found"})
		return
	}
	contentType, _ := service.OPDSAcquisitionMIMEForFilename(comic.Filename)
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(comic.Filename)})
	c.Header("Content-Disposition", disposition)
	c.Header("Content-Type", contentType)
	c.Header("Accept-Ranges", "bytes")
	c.Header("X-Accel-Buffering", "no")
	c.Header("X-Content-Type-Options", "nosniff")
	setOPDSPrivateResponseHeaders(c)
	http.ServeContent(c.Writer, c.Request, filepath.Base(comic.Filename), info.ModTime(), file)
}

// GET /api/opds/stream/:id?page={pageNumber}&width={maxWidth}
func (h *OPDSHandler) StreamPage(c *gin.Context) {
	comic, ok := getOPDSPublication(c.Param("id"))
	if !ok || !service.OPDSPSESupported(comic.Filename, comic.ComicType, comic.PageCount) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic page stream not found"})
		return
	}
	if err := checkComicDownloadAccess(c, comic.ID); err != nil {
		return
	}

	pageIndex, err := strconv.Atoi(c.Query("page"))
	if err != nil || pageIndex < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid page"})
		return
	}
	if pageIndex >= comic.PageCount {
		c.JSON(http.StatusNotFound, gin.H{"error": "Page not found"})
		return
	}

	maxWidth := 0
	if rawWidth := strings.TrimSpace(c.Query("width")); rawWidth != "" {
		maxWidth, err = strconv.Atoi(rawWidth)
		if err != nil || maxWidth < 0 || maxWidth > opdsPSEMaxWidth {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("width must be between 0 and %d", opdsPSEMaxWidth)})
			return
		}
	}

	result, err := service.GetOPDSPSEPageImage(comic.ID, pageIndex, maxWidth)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to render page"})
		return
	}
	if result == nil || len(result.Data) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Page not found"})
		return
	}

	sum := sha256.Sum256(result.Data)
	etag := fmt.Sprintf(`"%x"`, sum[:12])
	c.Header("Content-Type", "image/jpeg")
	c.Header("Content-Length", strconv.Itoa(len(result.Data)))
	c.Header("Cache-Control", "private, max-age=86400, must-revalidate")
	c.Header("Vary", "Authorization, Cookie")
	c.Header("ETag", etag)
	c.Header("X-Content-Type-Options", "nosniff")
	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "image/jpeg", result.Data)
}

func setOPDSPrivateResponseHeaders(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("Vary", "Authorization, Cookie")
}

func getOPDSPublication(comicID string) (*store.ComicListItem, bool) {
	comic, err := store.GetComicByID(comicID)
	if err != nil || comic == nil || comic.LibraryID == "" {
		return nil, false
	}
	if _, supported := service.OPDSAcquisitionMIMEForFilename(comic.Filename); !supported {
		return nil, false
	}
	library, err := store.GetLibraryByID(comic.LibraryID)
	if err != nil || library == nil || !library.Enabled || library.Type != "comic" {
		return nil, false
	}
	return comic, true
}

func getOPDSUserID(c *gin.Context) string {
	if value, exists := c.Get("auth_user"); exists {
		if user, ok := value.(*model.AuthUser); ok {
			return user.ID
		}
	}
	return ""
}

func getAccessibleOPDSSeries(c *gin.Context, seriesID string) (*store.OPDSSeriesRow, []string, bool) {
	if err := service.EnsureComicSeriesFresh(); err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to refresh comic series"))
		return nil, nil, false
	}
	libraryIDs, err := store.GetUserDownloadableLibraryIDs(getOPDSUserID(c))
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to resolve library access"))
		return nil, nil, false
	}
	rows, _, err := store.GetOPDSSeries(store.OPDSSeriesQueryOptions{
		LibraryIDs: libraryIDs,
		SeriesID:   seriesID,
		Limit:      1,
	})
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to get comic series"))
		return nil, nil, false
	}
	if len(rows) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic series not found"})
		return nil, nil, false
	}
	return &rows[0], libraryIDs, true
}

func getAccessibleOPDSCollection(c *gin.Context, collectionID int) (*store.OPDSCollectionRow, []string, bool) {
	if err := service.EnsureComicSeriesFresh(); err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to refresh comic series"))
		return nil, nil, false
	}
	libraryIDs, err := store.GetUserDownloadableLibraryIDs(getOPDSUserID(c))
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to resolve library access"))
		return nil, nil, false
	}
	rows, _, err := store.GetOPDSCollections(store.OPDSCollectionQueryOptions{
		LibraryIDs:   libraryIDs,
		CollectionID: collectionID,
		Limit:        1,
	})
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Failed to get comic collection"))
		return nil, nil, false
	}
	if len(rows) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic collection not found"})
		return nil, nil, false
	}
	return &rows[0], libraryIDs, true
}

func toOPDSComics(rows []store.OPDSComicRow) []service.OPDSComic {
	comics := make([]service.OPDSComic, 0, len(rows))
	for _, row := range rows {
		var editions []service.OPDSEditionLink
		if len(row.Editions) > 0 {
			editions = make([]service.OPDSEditionLink, 0, len(row.Editions))
			for _, ed := range row.Editions {
				editions = append(editions, service.OPDSEditionLink{
					ComicID:  ed.ComicID,
					Filename: ed.Filename,
					Format:   ed.Format,
					FileSize: ed.FileSize,
				})
			}
		}
		comics = append(comics, service.OPDSComic{
			ID:           row.ID,
			Title:        row.Title,
			Author:       row.Author,
			Description:  row.Description,
			Language:     row.Language,
			Genre:        row.Genre,
			Publisher:    row.Publisher,
			Year:         row.Year,
			PageCount:    row.PageCount,
			FileSize:     row.FileSize,
			AddedAt:      row.AddedAt,
			UpdatedAt:    row.UpdatedAt,
			Tags:         row.Tags,
			Filename:     row.Filename,
			ComicType:    row.ComicType,
			Collections:  toOPDSCollectionLinks(row),
			Editions:     editions,
			LastReadPage: row.LastReadPage,
			LastReadAt:   row.LastReadAt,
		})
	}
	return comics
}

func toOPDSCollectionLinks(row store.OPDSComicRow) []service.OPDSCollectionLink {
	links := make([]service.OPDSCollectionLink, 0, len(row.CollectionRefs)+1)
	seen := make(map[string]struct{}, len(row.CollectionRefs)+1)
	if row.SeriesID != "" {
		path := "/api/opds/series/" + url.PathEscape(row.SeriesID)
		seen[path] = struct{}{}
		links = append(links, service.OPDSCollectionLink{Path: path, Title: row.SeriesTitle})
	}
	for _, ref := range row.CollectionRefs {
		path := "/api/opds/collections/" + strconv.Itoa(ref.ID)
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}
		links = append(links, service.OPDSCollectionLink{Path: path, Title: ref.Title})
	}
	return links
}

func toOPDSSeriesComics(rows []store.OPDSComicRow) []service.OPDSComic {
	comics := toOPDSComics(rows)
	for i, row := range rows {
		title := strings.TrimSpace(row.DisplayLabel)
		if title == "" {
			title = strings.TrimSpace(row.Title)
		}
		if title == "" {
			title = strings.TrimSuffix(filepath.Base(row.Filename), filepath.Ext(row.Filename))
		}
		if section := strings.TrimSpace(row.SectionTitle); section != "" {
			title = section + " - " + title
		}
		comics[i].Title = title
	}
	return comics
}

func toOPDSCollectionComics(rows []store.OPDSComicRow) []service.OPDSComic {
	comics := toOPDSComics(rows)
	for index, row := range rows {
		seriesTitle := strings.TrimSpace(row.CollectionSeriesTitle)
		if seriesTitle == "" {
			continue
		}
		title := strings.TrimSpace(row.DisplayLabel)
		if title == "" {
			title = strings.TrimSpace(row.Title)
		}
		if title == "" {
			title = strings.TrimSuffix(filepath.Base(row.Filename), filepath.Ext(row.Filename))
		}
		if section := strings.TrimSpace(row.SectionTitle); section != "" {
			title = section + " - " + title
		}
		comics[index].Title = seriesTitle + " - " + title
	}
	return comics
}

func toOPDSSeries(rows []store.OPDSSeriesRow) []service.OPDSSeries {
	series := make([]service.OPDSSeries, 0, len(rows))
	for _, row := range rows {
		series = append(series, service.OPDSSeries{
			ID:        row.ID,
			Title:     row.Title,
			ItemCount: row.ItemCount,
			UpdatedAt: row.UpdatedAt,
		})
	}
	return series
}

func toOPDSCollections(rows []store.OPDSCollectionRow) []service.OPDSCollection {
	collections := make([]service.OPDSCollection, 0, len(rows))
	for _, row := range rows {
		collections = append(collections, service.OPDSCollection{
			ID:        strconv.Itoa(row.ID),
			Title:     row.Title,
			ItemCount: row.ItemCount,
			UpdatedAt: row.UpdatedAt,
		})
	}
	return collections
}
