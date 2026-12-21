package service

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nowen-reader/nowen-reader/internal/config"
)

const maxDirectoryImageSize = 20 << 20 // 20 MB

var (
	ErrInvalidDirectoryImage  = errors.New("invalid directory image filename")
	ErrDirectoryImageNotFound = errors.New("directory image not found")
	ErrDirectoryImageTooLarge = errors.New("directory image too large")
)

// DirectoryImageInfo 描述与当前书籍位于同一目录的图片文件。
type DirectoryImageInfo struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Matched bool   `json:"matched"` // 与当前书籍同名（不含扩展名，忽略大小写）
}

// DirectoryImageData 是同目录图片的二进制内容与 MIME 类型。
type DirectoryImageData struct {
	Data     []byte
	MimeType string
	Name     string
}

var commonCoverNames = map[string]struct{}{
	"cover":     {},
	"folder":    {},
	"poster":    {},
	"front":     {},
	"thumb":     {},
	"thumbnail": {},
}

func resolveComicDirectory(comicID string) (targetDir, realDir, realRoot, relDir, comicStem string, err error) {
	resolved, err := GlobalFileResolver.ResolveContentPath(comicID)
	if err != nil {
		return "", "", "", "", "", err
	}

	cleanPath := filepath.Clean(resolved.AbsolutePath)
	targetDir = filepath.Dir(cleanPath)

	realDir, err = filepath.EvalSymlinks(targetDir)
	if err != nil {
		return "", "", "", "", "", fmt.Errorf("resolve directory: %w", err)
	}

	if resolved.RootPath != "" {
		cleanRoot := filepath.Clean(resolved.RootPath)
		rel, relErr := filepath.Rel(cleanRoot, targetDir)
		if relErr != nil || strings.HasPrefix(rel, "..") {
			return "", "", "", "", "", fmt.Errorf("comic directory escapes library root")
		}
		realRoot, err = filepath.EvalSymlinks(cleanRoot)
		if err != nil {
			return "", "", "", "", "", fmt.Errorf("resolve library root: %w", err)
		}
		realRel, realRelErr := filepath.Rel(realRoot, realDir)
		if realRelErr != nil || strings.HasPrefix(realRel, "..") {
			return "", "", "", "", "", fmt.Errorf("comic real directory escapes library root")
		}
	}

	if resolved.IsFolder {
		comicStem = filepath.Base(cleanPath)
	} else {
		base := filepath.Base(cleanPath)
		comicStem = strings.TrimSuffix(base, filepath.Ext(base))
	}

	cleanRel := filepath.Clean(strings.TrimSuffix(resolved.RelativePath, "/"))
	relParent := filepath.ToSlash(filepath.Dir(cleanRel))
	if relParent == "." || relParent == "/" {
		relParent = ""
	}
	relDir = relParent

	return targetDir, realDir, realRoot, relDir, comicStem, nil
}

func isWithinAllowedBoundary(realFile, realDir, realRoot string) bool {
	if realRoot != "" {
		rel, err := filepath.Rel(realRoot, realFile)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			return false
		}
		return true
	}
	return filepath.Dir(realFile) == realDir
}

func directoryImageRank(name, comicStem string) int {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if comicStem != "" && strings.EqualFold(stem, comicStem) {
		return 0
	}
	if _, ok := commonCoverNames[strings.ToLower(stem)]; ok {
		return 1
	}
	if comicStem != "" && strings.Contains(strings.ToLower(stem), strings.ToLower(comicStem)) {
		return 2
	}
	return 3
}

// ListDirectoryImages 列出与当前书籍在同一目录下的所有合法图片文件。
// 与书籍同名的图片排在最前（matched=true），其次为常见封面命名（cover/folder 等）。
func ListDirectoryImages(comicID string) ([]DirectoryImageInfo, string, error) {
	targetDir, realDir, realRoot, relDir, comicStem, err := resolveComicDirectory(comicID)
	if err != nil {
		return nil, "", err
	}

	entries, err := os.ReadDir(targetDir)
	if err != nil {
		return nil, "", err
	}

	images := make([]DirectoryImageInfo, 0)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || !config.IsImageFile(name) {
			continue
		}

		fullPath := filepath.Join(targetDir, name)
		realFile, evalErr := filepath.EvalSymlinks(fullPath)
		if evalErr != nil {
			continue
		}
		if !isWithinAllowedBoundary(realFile, realDir, realRoot) {
			continue
		}

		info, statErr := os.Stat(realFile)
		if statErr != nil || !info.Mode().IsRegular() {
			continue
		}

		stem := strings.TrimSuffix(name, filepath.Ext(name))
		matched := comicStem != "" && strings.EqualFold(stem, comicStem)
		images = append(images, DirectoryImageInfo{
			Name:    name,
			Size:    info.Size(),
			Matched: matched,
		})
	}

	sort.Slice(images, func(i, j int) bool {
		ri := directoryImageRank(images[i].Name, comicStem)
		rj := directoryImageRank(images[j].Name, comicStem)
		if ri != rj {
			return ri < rj
		}
		li := strings.ToLower(images[i].Name)
		lj := strings.ToLower(images[j].Name)
		if li != lj {
			return li < lj
		}
		return images[i].Name < images[j].Name
	})

	return images, relDir, nil
}

// GetDirectoryImageData 读取与当前书籍同目录下的指定图片文件。
func GetDirectoryImageData(comicID, filename string) (*DirectoryImageData, error) {
	if !isSafeSingleImageFilename(filename) {
		return nil, ErrInvalidDirectoryImage
	}

	targetDir, realDir, realRoot, _, _, err := resolveComicDirectory(comicID)
	if err != nil {
		return nil, err
	}

	candidatePath := filepath.Join(targetDir, filename)
	if filepath.Dir(candidatePath) != targetDir {
		return nil, ErrInvalidDirectoryImage
	}

	realFile, err := filepath.EvalSymlinks(candidatePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrDirectoryImageNotFound
		}
		return nil, err
	}

	if !isWithinAllowedBoundary(realFile, realDir, realRoot) {
		return nil, ErrInvalidDirectoryImage
	}

	info, err := os.Stat(realFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrDirectoryImageNotFound
		}
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrDirectoryImageNotFound
	}
	if info.Size() > maxDirectoryImageSize {
		return nil, ErrDirectoryImageTooLarge
	}

	f, err := os.Open(realFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxDirectoryImageSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxDirectoryImageSize {
		return nil, ErrDirectoryImageTooLarge
	}

	return &DirectoryImageData{
		Data:     data,
		MimeType: detectDirectoryImageMimeType(filename, data),
		Name:     filename,
	}, nil
}

func isSafeSingleImageFilename(name string) bool {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return false
	}
	if strings.ContainsAny(name, "/\\\x00") {
		return false
	}
	if filepath.Base(name) != name {
		return false
	}
	return config.IsImageFile(name)
}

func detectDirectoryImageMimeType(filename string, data []byte) string {
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		brand := string(data[8:12])
		if brand == "avif" || brand == "avis" || brand == "mif1" {
			return "image/avif"
		}
	}
	detected := http.DetectContentType(data)
	if strings.HasPrefix(detected, "image/") {
		return detected
	}
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	case ".avif":
		return "image/avif"
	default:
		return "application/octet-stream"
	}
}
