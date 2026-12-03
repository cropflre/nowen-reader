package handler

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

const exportStreamBatchSize = 1000

// ExportHandler 处理数据导出相关的API请求。
type ExportHandler struct{}

// NewExportHandler 创建新的导出处理器。
func NewExportHandler() *ExportHandler {
	return &ExportHandler{}
}

// ExportJSON 流式导出所有阅读数据为JSON格式，避免百万级书库全量装入内存 OOM。
func (h *ExportHandler) ExportJSON(c *gin.Context) {
	userID := getUserID(c)
	var libraryIDs []string
	if userID != "" {
		if ids, err := store.GetUserAccessibleLibraryIDs(userID); err == nil {
			libraryIDs = ids
		}
	}

	stats, statsErr := store.GetEnhancedReadingStats(userID)
	tags, tagsErr := store.GetAllTags()
	categories, catsErr := store.GetAllCategories()

	filename := fmt.Sprintf("nowen-reader-export-%s.json", time.Now().Format("2006-01-02"))
	var bw *bufio.Writer
	started := false
	startStream := func() {
		if started {
			return
		}
		started = true
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.Status(http.StatusOK)
		bw = bufio.NewWriterSize(c.Writer, 64*1024)
		exportedAt, _ := json.Marshal(time.Now().UTC().Format(time.RFC3339))
		_, _ = bw.WriteString(`{"exportedAt":`)
		_, _ = bw.Write(exportedAt)
		_, _ = bw.WriteString(`,"version":"1.0","comics":[`)
	}

	first := true
	totalComics, err := store.StreamComicsForExport(store.ComicListOptions{
		FilterLibraryIDs: true,
		LibraryIDs:       libraryIDs,
		UserID:           userID,
	}, exportStreamBatchSize, func(batch []store.ComicListItem) error {
		startStream()
		for _, item := range batch {
			if !first {
				if err := bw.WriteByte(','); err != nil {
					return err
				}
			}
			first = false
			raw, mErr := json.Marshal(item)
			if mErr != nil {
				return mErr
			}
			if _, err := bw.Write(raw); err != nil {
				return err
			}
		}
		return bw.Flush()
	})
	if err != nil {
		if !started {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		log.Printf("[ExportJSON] stream comics failed mid-stream: %v", err)
		_ = bw.Flush()
		return
	}
	startStream()
	defer bw.Flush()

	_, _ = bw.WriteString(`],"totalComics":`)
	_, _ = bw.WriteString(strconv.Itoa(totalComics))

	if statsErr == nil && stats != nil {
		if raw, mErr := json.Marshal(stats); mErr == nil {
			_, _ = bw.WriteString(`,"readingStats":`)
			_, _ = bw.Write(raw)
		}
	}
	if tagsErr == nil {
		if raw, mErr := json.Marshal(tags); mErr == nil {
			_, _ = bw.WriteString(`,"tags":`)
			_, _ = bw.Write(raw)
		}
	}
	if catsErr == nil {
		if raw, mErr := json.Marshal(categories); mErr == nil {
			_, _ = bw.WriteString(`,"categories":`)
			_, _ = bw.Write(raw)
		}
	}
	_, _ = bw.WriteString("}\n")
}

// ExportCSV 导出阅读会话数据为CSV格式。
func (h *ExportHandler) ExportCSV(c *gin.Context) {
	stats, err := store.GetEnhancedReadingStats(getUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	filename := fmt.Sprintf("nowen-reader-sessions-%s.csv", time.Now().Format("2006-01-02"))
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
	c.Header("Content-Type", "text/csv; charset=utf-8")
	// 写入 BOM 使 Excel 正确识别 UTF-8
	c.Writer.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(c.Writer)
	defer w.Flush()

	// 表头
	w.Write([]string{
		"会话ID", "漫画ID", "漫画标题", "开始时间", "结束时间",
		"时长(秒)", "起始页", "结束页",
	})

	sessions, ok := stats["recentSessions"].([]map[string]interface{})
	if !ok {
		return
	}

	for _, s := range sessions {
		endedAt := ""
		if v, ok := s["endedAt"]; ok && v != nil {
			endedAt = fmt.Sprintf("%v", v)
		}
		w.Write([]string{
			fmt.Sprintf("%v", s["id"]),
			fmt.Sprintf("%v", s["comicId"]),
			fmt.Sprintf("%v", s["comicTitle"]),
			fmt.Sprintf("%v", s["startedAt"]),
			endedAt,
			fmt.Sprintf("%v", s["duration"]),
			fmt.Sprintf("%v", s["startPage"]),
			fmt.Sprintf("%v", s["endPage"]),
		})
	}
}

// ExportComicsCSV 流式导出漫画库为CSV格式。
func (h *ExportHandler) ExportComicsCSV(c *gin.Context) {
	uid := getUserID(c)
	var libraryIDs []string
	if uid != "" {
		if ids, err := store.GetUserAccessibleLibraryIDs(uid); err == nil {
			libraryIDs = ids
		}
	}

	filename := fmt.Sprintf("nowen-reader-comics-%s.csv", time.Now().Format("2006-01-02"))
	var w *csv.Writer
	started := false
	startStream := func() {
		if started {
			return
		}
		started = true
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Status(http.StatusOK)
		_, _ = c.Writer.Write([]byte{0xEF, 0xBB, 0xBF})
		w = csv.NewWriter(c.Writer)
		_ = w.Write([]string{
			"ID", "标题", "文件名", "作者", "出版社", "年份",
			"类型", "题材", "语言", "页数", "文件大小(bytes)",
			"阅读进度(%)", "总阅读时长(秒)", "评分", "收藏",
			"标签", "分类", "添加时间", "最后阅读时间",
		})
	}

	_, err := store.StreamComicsForExport(store.ComicListOptions{
		FilterLibraryIDs: uid != "",
		LibraryIDs:       libraryIDs,
		UserID:           uid,
	}, exportStreamBatchSize, func(batch []store.ComicListItem) error {
		startStream()
		for _, item := range batch {
			tags := ""
			for i, t := range item.Tags {
				if i > 0 {
					tags += "; "
				}
				tags += t.Name
			}
			cats := ""
			for i, cat := range item.Categories {
				if i > 0 {
					cats += "; "
				}
				cats += cat.Name
			}
			progress := 0
			if item.PageCount > 0 {
				progress = item.LastReadPage * 100 / item.PageCount
			}
			rating := ""
			if item.Rating != nil {
				rating = strconv.Itoa(*item.Rating)
			}
			fav := "否"
			if item.IsFavorite {
				fav = "是"
			}
			year := ""
			if item.Year != nil {
				year = strconv.Itoa(*item.Year)
			}
			lastRead := ""
			if item.LastReadAt != nil {
				lastRead = *item.LastReadAt
			}

			if err := w.Write([]string{
				item.ID, item.Title, item.Filename, item.Author, item.Publisher, year,
				item.ComicType, item.Genre, item.Language,
				strconv.Itoa(item.PageCount), strconv.FormatInt(item.FileSize, 10),
				strconv.Itoa(progress), strconv.Itoa(item.TotalReadTime), rating, fav,
				tags, cats, item.AddedAt, lastRead,
			}); err != nil {
				return err
			}
		}
		w.Flush()
		return w.Error()
	})
	if err != nil {
		if !started {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		log.Printf("[ExportComicsCSV] stream comics failed mid-stream: %v", err)
		w.Flush()
		return
	}
	startStream()
	w.Flush()
}
