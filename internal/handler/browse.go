package handler

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

// BrowseHandler 处理文件系统目录浏览请求。
type BrowseHandler struct{}

// NewBrowseHandler 创建新的 BrowseHandler。
func NewBrowseHandler() *BrowseHandler {
	return &BrowseHandler{}
}

// DirEntry 表示一个目录条目。
type DirEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// QuickPath 表示目录浏览器顶部的常用/已挂载快捷入口。
type QuickPath struct {
	Label string `json:"label"`
	Path  string `json:"path"`
	Kind  string `json:"kind"` // "accessible" | "library" | "mount"
}

// permissionHint 返回权限不足时的解决提示。
func permissionHint(path string) string {
	return fmt.Sprintf(
		"没有权限访问: %s\n"+
			"请尝试以下方式获取权限:\n"+
			"1. 在 docker-compose.yml 中设置 PUID/PGID 环境变量, 匹配你 NAS 文件的 UID/GID:\n"+
			"   environment:\n"+
			"     - PUID=1000\n"+
			"     - PGID=1000\n"+
			"   (可通过 SSH 执行 ls -ln %s 查看文件的 UID/GID)\n"+
			"2. SSH 到服务器执行: chmod -R 755 %s\n"+
			"3. 或更改目录所有者: chown -R 1001:1001 %s\n"+
			"4. Docker 用户请确保在 docker-compose.yml 中正确挂载了该目录\n"+
			"5. 飞牛/绿联/群晖 NAS 请确认已在存储空间/卷挂载中映射该目录（飞牛应用中心添加「可访问的文件」后需停用再重新启动应用）",
		path, path, path, path,
	)
}

func isReadableDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func hasVisibleEntries(path string) bool {
	entries, err := os.ReadDir(path)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".") {
			return true
		}
	}
	return false
}

func normalizeQuickPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if !filepath.IsAbs(trimmed) {
		abs, err := filepath.Abs(trimmed)
		if err != nil {
			return ""
		}
		trimmed = abs
	}
	return filepath.Clean(trimmed)
}

// collectQuickPaths 收集当前环境下真实存在且可读的书库/挂载快捷目录。
func collectQuickPaths() []QuickPath {
	seen := make(map[string]struct{})
	result := make([]QuickPath, 0, 8)

	add := func(label, rawPath, kind string, requireNonEmpty bool) {
		cleaned := normalizeQuickPath(rawPath)
		if cleaned == "" || cleaned == "/" {
			return
		}
		if _, exists := seen[cleaned]; exists {
			return
		}
		if !isReadableDir(cleaned) {
			return
		}
		if requireNonEmpty && !hasVisibleEntries(cleaned) {
			return
		}
		seen[cleaned] = struct{}{}
		result = append(result, QuickPath{
			Label: label,
			Path:  cleaned,
			Kind:  kind,
		})
	}

	// 1. 飞牛或容器注入的动态授权目录（冒号分隔）
	if accessible := strings.TrimSpace(os.Getenv("NOWEN_ACCESSIBLE_PATHS")); accessible != "" {
		for _, item := range strings.Split(accessible, string(os.PathListSeparator)) {
			cleaned := normalizeQuickPath(item)
			if cleaned == "" {
				continue
			}
			base := filepath.Base(cleaned)
			if base == "" || base == "." || base == string(filepath.Separator) {
				base = cleaned
			}
			add("授权: "+base, cleaned, "accessible", false)
		}
	}

	// 2. 默认书库与共享目录
	comicsDir := normalizeQuickPath(os.Getenv("COMICS_DIR"))
	novelsDir := normalizeQuickPath(os.Getenv("NOVELS_DIR"))
	if strings.HasPrefix(comicsDir, "/library/") || strings.HasPrefix(novelsDir, "/library/") {
		add("共享书库", "/library", "library", false)
	}
	if comicsDir != "" {
		add("默认漫画目录", comicsDir, "library", false)
	}
	if novelsDir != "" {
		add("默认小说目录", novelsDir, "library", false)
	}

	// 3. EXTRA_DIRS（逗号分隔）
	if extraDirs := strings.TrimSpace(os.Getenv("EXTRA_DIRS")); extraDirs != "" {
		for _, item := range strings.Split(extraDirs, ",") {
			cleaned := normalizeQuickPath(item)
			if cleaned == "" {
				continue
			}
			add(filepath.Base(cleaned), cleaned, "accessible", false)
		}
	}

	// 4. 常见 NAS / Docker 挂载点（仅 Linux 宿主机/容器生效，且目录内有可见内容时展示，避免空目录及 macOS /Library 误匹配）
	if runtime.GOOS == "linux" {
		commonMounts := []struct {
			label string
			path  string
		}{
			{"共享书库", "/library"},
			{"/vol1", "/vol1"},
			{"/vol2", "/vol2"},
			{"/vol3", "/vol3"},
			{"/vol00", "/vol00"},
			{"/vol02", "/vol02"},
			{"/volume1", "/volume1"},
			{"/volume2", "/volume2"},
			{"/mnt", "/mnt"},
			{"/media", "/media"},
			{"/comics", "/comics"},
			{"/novels", "/novels"},
			{"/books", "/books"},
		}
		for _, m := range commonMounts {
			add(m.label, m.path, "mount", true)
		}
	}

	return result
}

// GET /api/browse-dirs?path=/some/path
// 浏览服务器文件系统目录，返回指定路径下的子目录列表。
func (h *BrowseHandler) BrowseDirs(c *gin.Context) {
	requestPath := c.Query("path")

	// 默认根路径：根据操作系统不同
	if requestPath == "" {
		requestPath = "/"
	}

	// 清理路径
	requestPath = filepath.Clean(requestPath)

	// 检查路径是否存在
	info, err := os.Stat(requestPath)
	if err != nil {
		if os.IsNotExist(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "路径不存在: " + requestPath})
		} else if os.IsPermission(err) {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "没有权限访问此路径",
				"hint":  permissionHint(requestPath),
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "无法访问路径: " + err.Error()})
		}
		return
	}

	if !info.IsDir() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "指定路径不是目录"})
		return
	}

	// 读取子目录
	entries, err := os.ReadDir(requestPath)
	if err != nil {
		if os.IsPermission(err) {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "没有权限读取此目录",
				"hint":  permissionHint(requestPath),
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "无法读取目录内容: " + err.Error()})
		}
		return
	}

	// 只返回目录（不返回文件），并过滤隐藏目录
	dirs := make([]DirEntry, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		// 跳过隐藏目录（以 . 开头）
		if strings.HasPrefix(name, ".") {
			continue
		}
		dirs = append(dirs, DirEntry{
			Name: name,
			Path: filepath.Join(requestPath, name),
		})
	}

	// 按名称排序
	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})

	// 计算父目录
	parent := ""
	if requestPath != "/" {
		parent = filepath.Dir(requestPath)
	}

	c.JSON(http.StatusOK, gin.H{
		"current":    requestPath,
		"parent":     parent,
		"dirs":       dirs,
		"quickPaths": collectQuickPaths(),
	})
}
