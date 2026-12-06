package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync/atomic"
	"time"

	"github.com/nowen-reader/nowen-reader/internal/config"
)

// ============================================================
// 听书剧本持久化：DATA_DIR/audiobook/<comic>/<chapter>-<contentHash>-r<0|1>.json
//
// 文件名不含模型：同一章节内容同一时刻只保留最新一份剧本。PrepareAudiobook
// 命中时仍要求模型一致（沿用原语义）；清单接口则接受任意模型生成的剧本，
// 从而在不花 Token 的前提下复用已有成果。
// ============================================================

const (
	audiobookScriptVersion    = 1
	audiobookScriptMaxFiles   = 5000
	audiobookScriptPruneEvery = 50
	audiobookScriptTouchAfter = 24 * time.Hour
)

var (
	audiobookSafeIDRe    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,96}$`)
	audiobookHashRe      = regexp.MustCompile(`^[0-9a-f]{16}$`)
	audiobookScriptSaves atomic.Int64
)

type audiobookScriptFile struct {
	Version      int                    `json:"version"`
	ComicID      string                 `json:"comicId"`
	ChapterIndex int                    `json:"chapterIndex"`
	ContentHash  string                 `json:"contentHash"`
	IncludeRecap bool                   `json:"includeRecap"`
	Model        string                 `json:"model"`
	SavedAt      time.Time              `json:"savedAt"`
	Result       AudiobookPrepareResult `json:"result"`
}

func audiobookScriptsDir() string { return filepath.Join(config.DataDir(), "audiobook") }

// audiobookComicDirName 安全的目录名：常规 ID 原样使用，其余取哈希，杜绝路径穿越。
func audiobookComicDirName(comicID string) string {
	if audiobookSafeIDRe.MatchString(comicID) && comicID != "." && comicID != ".." {
		return comicID
	}
	sum := sha256.Sum256([]byte(comicID))
	return "h-" + hex.EncodeToString(sum[:12])
}

func audiobookScriptPath(comicID string, chapterIndex int, contentHash string, includeRecap bool) (string, bool) {
	if chapterIndex < 0 || !audiobookHashRe.MatchString(contentHash) {
		return "", false
	}
	recap := "r0"
	if includeRecap {
		recap = "r1"
	}
	name := fmt.Sprintf("%d-%s-%s.json", chapterIndex, contentHash, recap)
	return filepath.Join(audiobookScriptsDir(), audiobookComicDirName(comicID), name), true
}

func loadAudiobookScript(comicID string, chapterIndex int, contentHash string, includeRecap bool) (*audiobookScriptFile, bool) {
	path, ok := audiobookScriptPath(comicID, chapterIndex, contentHash, includeRecap)
	if !ok {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var f audiobookScriptFile
	if json.Unmarshal(data, &f) != nil || f.ComicID != comicID || f.ChapterIndex != chapterIndex ||
		f.ContentHash != contentHash || f.IncludeRecap != includeRecap || len(f.Result.Segments) == 0 {
		return nil, false
	}
	// 被读取的剧本刷新 mtime，修剪时优先删除长期没人听的。
	if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) > audiobookScriptTouchAfter {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
	return &f, true
}

func saveAudiobookScript(f audiobookScriptFile) error {
	path, ok := audiobookScriptPath(f.ComicID, f.ChapterIndex, f.ContentHash, f.IncludeRecap)
	if !ok {
		return fmt.Errorf("invalid audiobook script key")
	}
	f.Version = audiobookScriptVersion
	if f.SavedAt.IsZero() {
		f.SavedAt = time.Now().UTC()
	}
	f.Result.Cached = false
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".script-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	if audiobookScriptSaves.Add(1)%audiobookScriptPruneEvery == 0 {
		go pruneAudiobookScripts(audiobookScriptsDir(), audiobookScriptMaxFiles)
	}
	return nil
}

// FindCachedAudiobookScript 返回该章节当前内容已持久化的 AI 剧本（不限模型，
// 优先不含前情提要的版本）。只读磁盘，绝不调用 LLM。
func FindCachedAudiobookScript(comicID string, chapterIndex int, contentHash string) (*AudiobookPrepareResult, bool) {
	for _, recap := range []bool{false, true} {
		if f, ok := loadAudiobookScript(comicID, chapterIndex, contentHash, recap); ok {
			result := f.Result
			result.Cached = true
			return &result, true
		}
	}
	return nil, false
}

// DeleteAudiobookScripts 删除某本书的全部已持久化剧本。
func DeleteAudiobookScripts(comicID string) error {
	return os.RemoveAll(filepath.Join(audiobookScriptsDir(), audiobookComicDirName(comicID)))
}

// ClearAudiobookScriptStore 删除全部已持久化剧本（会导致后续重新消耗 Token）。
func ClearAudiobookScriptStore() error {
	return os.RemoveAll(audiobookScriptsDir())
}

func pruneAudiobookScripts(dir string, maxFiles int) {
	type entry struct {
		path string
		mod  time.Time
	}
	var files []entry
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".json" || d.Name() == audiobookCastFileName {
			return nil // 角色表不是剧本，不参与修剪
		}
		if info, infoErr := d.Info(); infoErr == nil {
			files = append(files, entry{path, info.ModTime()})
		}
		return nil
	})
	if len(files) <= maxFiles {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	removed := 0
	for _, f := range files[:len(files)-maxFiles] {
		if os.Remove(f.path) == nil {
			removed++
		}
	}
	log.Printf("[audiobook] 修剪剧本缓存 %d 个文件（上限 %d）", removed, maxFiles)
}
