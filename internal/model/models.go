package model

import "time"

// ============================================================
// User System
// ============================================================

type User struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	Password  string    `json:"-"` // never expose in JSON
	Nickname  string    `json:"nickname"`
	Role      string    `json:"role"` // "admin" | "user"
	AiEnabled bool      `json:"aiEnabled"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// AuthUser is the safe user representation returned to clients.
type AuthUser struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Nickname  string `json:"nickname"`
	Role      string `json:"role"`
	AiEnabled bool   `json:"aiEnabled"`
}

type UserSession struct {
	ID        string    `json:"id"` // uuid token
	UserID    string    `json:"userId"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

// APIKey is a revocable authentication credential owned by a user. SecretHash
// is stored server-side only; the plaintext key is returned once at creation.
type APIKey struct {
	ID         string     `json:"id"`
	UserID     string     `json:"userId,omitempty"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"keyPrefix"`
	SecretHash string     `json:"-"`
	ExpiresAt  *time.Time `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

// ============================================================
// Library System (书库权限)
// ============================================================

// Library 代表一个可扫描的书库/目录
type Library struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	Type              string     `json:"type"` // "comic" | "novel" | "mixed"
	SeriesEnabled     bool       `json:"seriesEnabled"`
	SeriesDepth       int        `json:"seriesDepth"`
	EditionMergeScope string     `json:"editionMergeScope"` // "directory" | "library" | "global"
	RootPath          string     `json:"rootPath"`
	RootPaths         []string   `json:"rootPaths,omitempty"` // 多目录支持，包含主路径和额外路径
	Enabled           bool       `json:"enabled"`
	SortOrder         int        `json:"sortOrder"`
	DefaultAccess     string     `json:"defaultAccess"` // "public" | "private"
	LastScanAt        *time.Time `json:"lastScanAt"`    // 上次扫描时间
	LastScanAdded     int        `json:"lastScanAdded"` // 上次扫描新增数
	LastScanTotal     int        `json:"lastScanTotal"` // 上次扫描文件总数
	ScanEnabled       bool       `json:"scanEnabled"`   // 是否参与自动扫描
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

// UserLibraryAccess 保存用户对特定书库的访问权限
type UserLibraryAccess struct {
	UserID      string    `json:"userId"`
	LibraryID   string    `json:"libraryId"`
	CanView     bool      `json:"canView"`
	CanDownload bool      `json:"canDownload"`
	CanManage   bool      `json:"canManage"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ============================================================
// User Groups (用户组)
// ============================================================

// UserGroup 代表一组用户的集合，用于批量管理书库权限。
type UserGroup struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	// 查询时填充
	MemberCount int `json:"memberCount,omitempty"`
}

// UserGroupMember 保存用户和用户组的多对多关系。
type UserGroupMember struct {
	GroupID   string    `json:"groupId"`
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
}

// GroupLibraryAccess 保存用户组对书库的访问权限。
// 当用户属于某个组时，继承该组对书库的访问权限。
type GroupLibraryAccess struct {
	GroupID     string    `json:"groupId"`
	LibraryID   string    `json:"libraryId"`
	CanView     bool      `json:"canView"`
	CanDownload bool      `json:"canDownload"`
	CanManage   bool      `json:"canManage"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ============================================================
// Comics
// ============================================================

type Comic struct {
	ID        string    `json:"id"` // md5 hash from filename
	Filename  string    `json:"filename"`
	Title     string    `json:"title"`
	PageCount int       `json:"pageCount"`
	FileSize  int64     `json:"fileSize"`
	AddedAt   time.Time `json:"addedAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	// Reading progress
	LastReadPage int        `json:"lastReadPage"`
	LastReadAt   *time.Time `json:"lastReadAt"`

	// Favorite & Rating
	IsFavorite bool `json:"isFavorite"`
	Rating     *int `json:"rating"` // 1-5, nullable

	// Custom sort order
	SortOrder int `json:"sortOrder"`

	// Total reading duration in seconds
	TotalReadTime int `json:"totalReadTime"`

	// Metadata (from scraping)
	Author         string `json:"author"`
	Publisher      string `json:"publisher"`
	Year           *int   `json:"year"`
	Description    string `json:"description"`
	Language       string `json:"language"`
	Genre          string `json:"genre"`          // comma-separated
	MetadataSource string `json:"metadataSource"` // "comicvine" | "anilist" | "manual"
	CoverImageURL    string  `json:"coverImageUrl"`    // external cover URL
	CoverAspectRatio float64 `json:"coverAspectRatio"` // width/height ratio (>1 = landscape)

	// Library access control
	LibraryID    string `json:"libraryId"`    // 书库ID
	RelativePath string `json:"relativePath"` // 相对于书库根目录的路径

	// Relations (populated by queries)
	Tags       []Tag      `json:"tags,omitempty"`
	Categories []Category `json:"categories,omitempty"`
	CanManage  bool       `json:"canManage,omitempty"`
}

// ============================================================
// Tags
// ============================================================

type Tag struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Color      string `json:"color"`
	ComicCount int    `json:"comicCount,omitempty"` // populated by queries with COUNT
}

type ComicTag struct {
	ComicID string `json:"comicId"`
	TagID   int    `json:"tagId"`
}

// ============================================================
// Categories
// ============================================================

type Category struct {
	ID         int       `json:"id"`
	Name       string    `json:"name"`
	Slug       string    `json:"slug"`
	Icon       string    `json:"icon"`
	SortOrder  int       `json:"sortOrder"`
	CreatedAt  time.Time `json:"createdAt"`
	ComicCount int       `json:"comicCount,omitempty"` // populated by queries with COUNT
}

type ComicCategory struct {
	ComicID    string `json:"comicId"`
	CategoryID int    `json:"categoryId"`
}

// ============================================================
// User-specific Comic State (用户个人漫画状态)
// ============================================================

// UserComicState 保存每个用户对每部漫画的个人状态。
// Comic 表中仍保留 lastReadPage/isFavorite 等字段作为全局默认值（单用户兼容）。
type UserComicState struct {
	UserID                string     `json:"userId"`
	ComicID               string     `json:"comicId"`
	LastReadPage          int        `json:"lastReadPage"`
	LastReadPositionRatio float64    `json:"lastReadPositionRatio"`
	LastReadAt            *time.Time `json:"lastReadAt"`
	IsFavorite            bool       `json:"isFavorite"`
	Rating                *int       `json:"rating"`
	TotalReadTime         int        `json:"totalReadTime"`
	ReadingStatus         string     `json:"readingStatus"`
}

// UserBookmark 保存用户跨端同步的漫画页签或小说书签。
type UserBookmark struct {
	ID            string  `json:"id"`
	UserID        string  `json:"userId,omitempty"`
	ComicID       string  `json:"comicId"`
	PageIndex     int     `json:"pageIndex"`
	PositionRatio float64 `json:"positionRatio"`
	ChapterTitle  string  `json:"chapterTitle"`
	Name          string  `json:"name"`
	Note          string  `json:"note"`
	CreatedAt     int64   `json:"createdAt"`
	UpdatedAt     int64   `json:"updatedAt"`
}

// UserHighlight 保存用户小说划线标注与读书笔记。
type UserHighlight struct {
	ID           string `json:"id"`
	UserID       string `json:"userId,omitempty"`
	ComicID      string `json:"comicId"`
	ChapterIndex int    `json:"chapterIndex"`
	ChapterTitle string `json:"chapterTitle"`
	Text         string `json:"text"`
	Note         string `json:"note"`
	Color        string `json:"color"`
	StartOffset  int    `json:"startOffset"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

// UserReaderPreference 保存用户级、系列级、单作级阅读器偏好。
type UserReaderPreference struct {
	UserID    string                 `json:"userId,omitempty"`
	Scope     string                 `json:"scope"`
	Prefs     map[string]interface{} `json:"prefs"`
	UpdatedAt string                 `json:"updatedAt,omitempty"`
}

// ============================================================
// Reading Sessions
// ============================================================

type ReadingSession struct {
	ID        int        `json:"id"`
	ComicID   string     `json:"comicId"`
	UserID    string     `json:"userId"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
	Duration  int        `json:"duration"` // seconds
	StartPage int        `json:"startPage"`
	EndPage   int        `json:"endPage"`
}

// ============================================================
// Comic Groups (自定义合并分组)
// ============================================================

type ComicGroup struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	UserID    string    `json:"userId"`
	CoverURL  string    `json:"coverUrl"`
	SortOrder int       `json:"sortOrder"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// 查询时填充
	ComicCount int `json:"comicCount,omitempty"`
}

type ComicGroupItem struct {
	GroupID   int    `json:"groupId"`
	ComicID   string `json:"comicId"`
	SortIndex int    `json:"sortIndex"`
}

type ComicGroupSeriesItem struct {
	GroupID   int    `json:"groupId"`
	SeriesID  string `json:"seriesId"`
	SortIndex int    `json:"sortIndex"`
}

// ============================================================
// Multi-Format Editions & Physical Directory Location
// ============================================================

// ComicFileLocation 描述单个格式版本对应的书库相对目录及（管理员可见的）真实物理路径。
type ComicFileLocation struct {
	LibraryID    string `json:"libraryId"`
	LibraryName  string `json:"libraryName"`
	Filename     string `json:"filename"`
	RelativePath string `json:"relativePath"`
	RelativeDir  string `json:"relativeDir"`
	BaseName     string `json:"baseName"`
	Format       string `json:"format"`
	EditionLabel string `json:"editionLabel,omitempty"`
	CanDownload  bool   `json:"canDownload"`
	CanManage    bool   `json:"canManage,omitempty"`
	RootPath     string `json:"rootPath,omitempty"`
	RealDirPath  string `json:"realDirPath,omitempty"`
	AbsolutePath string `json:"absolutePath,omitempty"`
	ExistsOnDisk *bool  `json:"existsOnDisk,omitempty"`
}

// ComicEditionInfo 描述同一本书下的单个格式/版本条目。
type ComicEditionInfo struct {
	ComicID         string             `json:"comicId"`
	Title           string             `json:"title"`
	Format          string             `json:"format"`
	EditionLabel    string             `json:"editionLabel,omitempty"`
	IsCurrent       bool               `json:"isCurrent"`
	IsFormatPrimary bool               `json:"isFormatPrimary"`
	IsPreferred     bool               `json:"isPreferred"`
	DetectionSource string             `json:"detectionSource,omitempty"`
	FileSize        int64              `json:"fileSize"`
	PageCount       int                `json:"pageCount"`
	LastReadPage    int                `json:"lastReadPage"`
	LastReadAt      *string            `json:"lastReadAt"`
	ReadingStatus   string             `json:"readingStatus"`
	TotalReadTime   int                `json:"totalReadTime"`
	ReaderURL       string             `json:"readerUrl"`
	DownloadURL     string             `json:"downloadUrl,omitempty"`
	FileLocation    *ComicFileLocation `json:"fileLocation,omitempty"`
}
