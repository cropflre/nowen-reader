package archive

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/nowen-reader/nowen-reader/internal/config"
)

// ============================================================
// 纯 Go MOBI/AZW3 解析器
// 支持 MOBI (Mobipocket) 和 AZW3 (KF8) 格式
// 无需外部依赖（Calibre ebook-convert）
// ============================================================

// MOBI 格式常量
const (
	mobiMagicMOBI = "MOBI"
	mobiMagicBOOK = "BOOK" // PalmDB type for Mobipocket
	mobiMagicEXTH = "EXTH"

	// PalmDOC 压缩类型
	palmDocNoCompression = 1
	palmDocPalmDOC       = 2
	palmDocHuffCDIC      = 17480

	// MOBI 类型
	mobiTypeMobipocket = 2
	mobiTypeKF8        = 248 // AZW3/KF8

	// MOBI 编码
	mobiEncodingLatin1 = 1252
	mobiEncodingUTF8   = 65001

	// EXTH 记录类型
	exthAuthor      = 100
	exthPublisher   = 101
	exthDescription = 103
	exthISBN        = 104
	exthSubject     = 105
	exthDate        = 106
	exthKF8Boundary = 121 // KF8 boundary record index
	exthCoverOffset = 201 // Cover image offset from firstImageIdx
	exthThumbOffset = 202 // Thumbnail image offset from firstImageIdx
	exthTitle       = 503
	exthLanguage    = 524

	// KF8 资源记录标识
	kf8ResourceMagicFDST = "FDST"
	kf8ResourceMagicSKEL = "SKEL"
	kf8ResourceMagicFRAG = "FRAG"
	mobiMagicHUFF        = "HUFF"
	mobiMagicCDIC        = "CDIC"
)

// palmDBHeader PalmDB 文件头（78 字节）
type palmDBHeader struct {
	Name           [32]byte
	Attributes     uint16
	Version        uint16
	CreationDate   uint32
	ModDate        uint32
	BackupDate     uint32
	ModNum         uint32
	AppInfoOffset  uint32
	SortInfoOffset uint32
	Type           [4]byte
	Creator        [4]byte
	UniqueIDSeed   uint32
	NextRecordList uint32
	NumRecords     uint16
}

// palmDBRecord PalmDB 记录偏移表项
type palmDBRecord struct {
	Offset     uint32
	Attributes uint8
	UniqueID   [3]byte
}

// mobiHeader MOBI 头部结构
type mobiHeader struct {
	Compression    uint16
	_              uint16 // unused
	TextLength     uint32
	RecordCount    uint16
	RecordSize     uint16
	EncryptionType uint16
	_              uint16 // unused
}

// mobiExthRecord EXTH 扩展头记录
type mobiExthRecord struct {
	Type   uint32
	Length uint32
	Data   []byte
}

// mobiBook 解析后的 MOBI 书籍数据
type mobiBook struct {
	filePath string
	fileData []byte

	// PalmDB
	pdbHeader palmDBHeader
	records   []palmDBRecord

	// MOBI 头部字段
	compression    uint16
	textLength     uint32
	textRecCount   uint16
	recordSize     uint16
	encryptionType uint16
	mobiType       uint32
	encoding       uint32
	mobiHeaderLen  uint32
	headerVersion  uint32 // MOBI header version (≥ 8 indicates KF8)
	isKF8          bool   // whether this is a KF8/AZW3 file
	firstImageIdx  uint32
	firstResIdx    uint32 // first non-book record index
	huffRecordIdx  uint32 // first HUFF/CDIC record index
	huffRecordCnt  uint32 // total HUFF + CDIC record count
	fdstOffset     uint32 // KF8 FDST record index
	fdstCount      uint32 // KF8 FDST flow count
	extraDataFlags uint16 // trailing data entry flags (MOBI header offset 242)
	kf8Boundary    int    // KF8 boundary record index (-1 if not KF8 dual)
	coverOffset    int    // EXTH 201 cover offset relative to firstImageIdx (-1 if unset)
	thumbOffset    int    // EXTH 202 thumbnail offset relative to firstImageIdx (-1 if unset)

	// EXTH 元数据
	title       string
	author      string
	publisher   string
	description string
	isbn        string
	subject     string
	date        string
	language    string

	// 解析后的内容
	htmlContent string
	images      []mobiImage
	chapters    []mobiChapter
}

// mobiImage MOBI 中的图片资源
type mobiImage struct {
	index        int // 顺序索引（0, 1, 2, ...，供漫画页表使用）
	recordOffset int // 相对 firstImageIdx 的记录偏移（0-based，供 recindex/kindle:embed/coverOffset 使用）
	data         []byte
	mimeType     string
}

// mobiChapter MOBI 中的章节
type mobiChapter struct {
	title       string
	htmlContent string
	textContent string
}

// ============================================================
// MOBI Reader（实现 archive.Reader 接口）
// ============================================================

type mobiReader struct {
	book     *mobiBook
	entries  []Entry
	chapters []mobiChapter
	mu       sync.RWMutex
	comicID  string
}

func (r *mobiReader) SetComicID(id string) {
	r.mu.Lock()
	r.comicID = id
	r.mu.Unlock()
}

func (r *mobiReader) getComicID() string {
	r.mu.RLock()
	id := r.comicID
	r.mu.RUnlock()
	return id
}

func newNativeMobiReader(fp string) (*mobiReader, error) {
	data, err := os.ReadFile(fp)
	if err != nil {
		return nil, fmt.Errorf("read mobi file %s: %w", fp, err)
	}

	book, err := parseMobi(data, fp)
	if err != nil {
		return nil, fmt.Errorf("parse mobi %s: %w", fp, err)
	}

	r := &mobiReader{
		book: book,
	}

	// ListEntries is always the chapter index. Comic mode uses the separate
	// embedded image index, so illustrations must never displace chapters.
	r.chapters = book.chapters
	r.entries = make([]Entry, len(r.chapters))
	for i := range r.chapters {
		r.entries[i].Name = fmt.Sprintf("chapter-%04d.html", i+1)
	}

	return r, nil
}

func (r *mobiReader) ListEntries() []Entry {
	return r.entries
}

func (r *mobiReader) ExtractEntry(entryName string) ([]byte, error) {
	for i, e := range r.entries {
		if e.Name == entryName {
			if i < len(r.chapters) {
				ch := r.chapters[i]
				if ch.htmlContent != "" {
					html := ch.htmlContent
					if comicID := r.getComicID(); comicID != "" {
						html = rewriteMobiImageURLs(html, comicID)
					}
					return []byte(html), nil
				}
				return []byte(ch.textContent), nil
			}
		}
	}

	// 尝试提取图片资源（通过 recindex: 或 mobi-image- 前缀）
	if data, _, err := r.GetResourceData(entryName); err == nil {
		return data, nil
	}

	return nil, fmt.Errorf("entry not found in mobi: %s", entryName)
}

// GetResourceData 按资源路径提取 MOBI/AZW3 内嵌图片资源。
// 支持 "mobi-image-{recordOffset}" 和 "recindex:{1-based-index}" 格式。
func (r *mobiReader) GetResourceData(resourcePath string) ([]byte, string, error) {
	if r.book == nil {
		return nil, "", fmt.Errorf("mobi book not loaded")
	}

	if strings.HasPrefix(resourcePath, "mobi-image-") {
		raw := strings.TrimPrefix(resourcePath, "mobi-image-")
		offset, err := strconv.Atoi(raw)
		if err != nil {
			return nil, "", fmt.Errorf("invalid mobi image resource path: %s", resourcePath)
		}
		if img, ok := r.book.findImageByRecordOffset(offset); ok {
			return img.data, img.mimeType, nil
		}
		if offset >= 0 && offset < len(r.book.images) {
			img := r.book.images[offset]
			return img.data, img.mimeType, nil
		}
		return nil, "", fmt.Errorf("mobi image resource not found: %s", resourcePath)
	}

	if strings.HasPrefix(resourcePath, "recindex:") {
		raw := strings.TrimPrefix(resourcePath, "recindex:")
		idx, err := strconv.Atoi(raw)
		if err != nil {
			return nil, "", fmt.Errorf("invalid mobi recindex path: %s", resourcePath)
		}
		// MOBI recindex 通常为 1-based（相对 firstImageIdx）；先按 1-based recordOffset 查找，再按 0-based 兼容查找
		if idx > 0 {
			if img, ok := r.book.findImageByRecordOffset(idx - 1); ok {
				return img.data, img.mimeType, nil
			}
		}
		for _, img := range r.book.images {
			if img.index == idx {
				return img.data, img.mimeType, nil
			}
		}
		return nil, "", fmt.Errorf("mobi recindex not found: %s", resourcePath)
	}

	return nil, "", fmt.Errorf("unsupported mobi resource path: %s", resourcePath)
}

var mobiImgRefURLRegex = regexp.MustCompile(`(src\s*=\s*["'])mobi-img-ref:(\d+)(["'])`)

func rewriteMobiImageURLs(html string, comicID string) string {
	return mobiImgRefURLRegex.ReplaceAllStringFunc(html, func(match string) string {
		parts := mobiImgRefURLRegex.FindStringSubmatch(match)
		if len(parts) < 4 {
			return match
		}
		url := config.JoinBasePath("/api/comics/" + comicID + "/epub-resource/mobi-image-" + parts[2])
		return parts[1] + url + parts[3]
	})
}

// ExtractEntryText 返回章节的纯文本内容
func (r *mobiReader) ExtractEntryText(entryName string) ([]byte, error) {
	for i, e := range r.entries {
		if e.Name == entryName {
			return []byte(r.chapters[i].textContent), nil
		}
	}
	return nil, fmt.Errorf("entry not found in mobi: %s", entryName)
}

func (r *mobiReader) Close() {
	// 释放内存
	if r.book != nil {
		r.book.fileData = nil
		r.book.images = nil
	}
}

// GetCoverImage 获取 MOBI 封面图片
func (r *mobiReader) GetCoverImage() ([]byte, error) {
	if r.book == nil {
		return nil, fmt.Errorf("no cover image found in MOBI")
	}
	if r.book.coverOffset >= 0 {
		if img, ok := r.book.findImageByRecordOffset(r.book.coverOffset); ok {
			return img.data, nil
		}
	}
	if r.book.thumbOffset >= 0 {
		if img, ok := r.book.findImageByRecordOffset(r.book.thumbOffset); ok {
			return img.data, nil
		}
	}
	if len(r.book.images) > 0 {
		return r.book.images[0].data, nil
	}
	return nil, fmt.Errorf("no cover image found in MOBI")
}

// GetChapterTitles 获取章节标题列表
func (r *mobiReader) GetChapterTitles() []string {
	titles := make([]string, len(r.chapters))
	for i, ch := range r.chapters {
		titles[i] = ch.title
	}
	return titles
}

// ============================================================
// MOBI 格式解析核心
// ============================================================

func parseMobi(data []byte, filePath string) (*mobiBook, error) {
	if len(data) < 78 {
		return nil, fmt.Errorf("file too small to be a valid MOBI file")
	}

	book := &mobiBook{
		filePath:    filePath,
		fileData:    data,
		kf8Boundary: -1,
		coverOffset: -1,
		thumbOffset: -1,
	}

	// 1. 解析 PalmDB 头部
	if err := book.parsePDBHeader(); err != nil {
		return nil, fmt.Errorf("parse PDB header: %w", err)
	}

	// 2. 解析记录偏移表
	if err := book.parsePDBRecords(); err != nil {
		return nil, fmt.Errorf("parse PDB records: %w", err)
	}

	// 3. 解析 Record 0（MOBI 头部 + EXTH）
	if err := book.parseRecord0(); err != nil {
		return nil, fmt.Errorf("parse Record 0: %w", err)
	}

	// 4. 提取文本内容
	if err := book.extractText(); err != nil {
		return nil, fmt.Errorf("extract text: %w", err)
	}

	// 5. 提取图片资源
	book.extractImages()

	// 6. 分割章节
	book.splitChapters()

	// 7. 如果标题是 Calibre 内部 ID（如 "CR!6HCD1AS3010MFE8P4K8H6Q9D2QQ0"），
	//    尝试从 HTML 的 <title> 或 <dc:title> 标签提取真实标题
	if book.title == "" || isCalibreInternalID(book.title) {
		if extracted := extractTitleFromHTML(book.htmlContent); extracted != "" {
			book.title = extracted
		} else {
			// 最后回退：使用文件名（去除扩展名）
			base := path.Base(filePath)
			ext := path.Ext(base)
			book.title = strings.TrimSuffix(base, ext)
		}
	}

	log.Printf("[mobi] Parsed %s: type=%d, headerVer=%d, isKF8=%v, encoding=%d, chapters=%d, images=%d, title=%q",
		path.Base(filePath), book.mobiType, book.headerVersion, book.isKF8, book.encoding,
		len(book.chapters), len(book.images), book.title)

	return book, nil
}

// parsePDBHeader 解析 PalmDB 文件头
func (book *mobiBook) parsePDBHeader() error {
	r := bytes.NewReader(book.fileData)
	if err := binary.Read(r, binary.BigEndian, &book.pdbHeader); err != nil {
		return fmt.Errorf("read PDB header: %w", err)
	}
	return nil
}

// isCalibreInternalID 检测字符串是否为 Calibre 生成的内部 ID
// Calibre 内部 ID 格式：CR!XXXXXXXXXXXXXXX（以 "CR!" 开头，后跟字母数字）
func isCalibreInternalID(s string) bool {
	return strings.HasPrefix(s, "CR!") && len(s) > 3
}

// extractTitleFromHTML 从 HTML 内容中提取 <title> 标签文本
func extractTitleFromHTML(html string) string {
	// 尝试匹配 <title>...</title>
	re := regexp.MustCompile(`(?i)<title[^>]*>(.*?)</title>`)
	matches := re.FindStringSubmatch(html)
	if len(matches) >= 2 {
		title := strings.TrimSpace(matches[1])
		// 去除 HTML 实体
		title = strings.ReplaceAll(title, "&amp;", "&")
		title = strings.ReplaceAll(title, "&lt;", "<")
		title = strings.ReplaceAll(title, "&gt;", ">")
		title = strings.ReplaceAll(title, "&quot;", `"`)
		title = strings.ReplaceAll(title, "&#39;", "'")
		if title != "" && !isCalibreInternalID(title) {
			return title
		}
	}
	return ""
}

// parsePDBRecords 解析 PalmDB 记录偏移表
func (book *mobiBook) parsePDBRecords() error {
	numRecords := int(book.pdbHeader.NumRecords)
	if numRecords == 0 {
		return fmt.Errorf("no records in PDB file")
	}

	book.records = make([]palmDBRecord, numRecords)
	offset := 78 // PDB header size
	r := bytes.NewReader(book.fileData[offset:])

	for i := 0; i < numRecords; i++ {
		var rec palmDBRecord
		if err := binary.Read(r, binary.BigEndian, &rec.Offset); err != nil {
			return fmt.Errorf("read record %d offset: %w", i, err)
		}
		if err := binary.Read(r, binary.BigEndian, &rec.Attributes); err != nil {
			return fmt.Errorf("read record %d attributes: %w", i, err)
		}
		if _, err := r.Read(rec.UniqueID[:]); err != nil {
			return fmt.Errorf("read record %d uniqueID: %w", i, err)
		}
		book.records[i] = rec
	}

	return nil
}

// getRecordData 获取指定记录的数据
func (book *mobiBook) getRecordData(index int) ([]byte, error) {
	if index < 0 || index >= len(book.records) {
		return nil, fmt.Errorf("record index %d out of range (0-%d)", index, len(book.records)-1)
	}

	start := int(book.records[index].Offset)
	var end int
	if index+1 < len(book.records) {
		end = int(book.records[index+1].Offset)
	} else {
		end = len(book.fileData)
	}

	if start > len(book.fileData) || end > len(book.fileData) || start >= end {
		return nil, fmt.Errorf("invalid record %d bounds: start=%d, end=%d, fileSize=%d", index, start, end, len(book.fileData))
	}

	return book.fileData[start:end], nil
}

// parseRecord0 解析 Record 0（PalmDOC 头 + MOBI 头 + EXTH）
func (book *mobiBook) parseRecord0() error {
	rec0, err := book.getRecordData(0)
	if err != nil {
		return fmt.Errorf("get record 0: %w", err)
	}

	if len(rec0) < 16 {
		return fmt.Errorf("record 0 too small: %d bytes", len(rec0))
	}

	// PalmDOC 头部（16 字节）
	book.compression = binary.BigEndian.Uint16(rec0[0:2])
	book.textLength = binary.BigEndian.Uint32(rec0[4:8])
	book.textRecCount = binary.BigEndian.Uint16(rec0[8:10])
	book.recordSize = binary.BigEndian.Uint16(rec0[10:12])
	book.encryptionType = binary.BigEndian.Uint16(rec0[12:14])

	if book.encryptionType != 0 {
		return fmt.Errorf("encrypted MOBI files are not supported (encryption type: %d)", book.encryptionType)
	}

	// 检查是否有 MOBI 头部
	if len(rec0) < 20 {
		// 纯 PalmDOC 文件，没有 MOBI 头
		book.encoding = mobiEncodingLatin1
		return nil
	}

	// MOBI 头部从偏移 16 开始
	mobiStart := 16
	if len(rec0) < mobiStart+4 {
		return nil
	}

	// 检查 MOBI 魔数
	magic := string(rec0[mobiStart : mobiStart+4])
	if magic != mobiMagicMOBI {
		// 没有 MOBI 头，可能是纯 PalmDOC
		book.encoding = mobiEncodingLatin1
		return nil
	}

	// 解析 MOBI 头部字段（MOBI 规范中的偏移量均相对 Record 0 起始位置）
	if len(rec0) < mobiStart+8 {
		return fmt.Errorf("MOBI header too short")
	}
	book.mobiHeaderLen = binary.BigEndian.Uint32(rec0[mobiStart+4 : mobiStart+8])
	headerEnd := mobiStart + int(book.mobiHeaderLen)
	if headerEnd > len(rec0) {
		headerEnd = len(rec0)
	}

	if headerEnd >= 28 {
		book.mobiType = binary.BigEndian.Uint32(rec0[24:28])
	}

	if headerEnd >= 32 {
		book.encoding = binary.BigEndian.Uint32(rec0[28:32])
	} else {
		book.encoding = mobiEncodingLatin1
	}

	if headerEnd >= 40 {
		book.headerVersion = binary.BigEndian.Uint32(rec0[36:40])
	}

	// First non-book record index (Record 0 偏移 80)
	if headerEnd >= 84 {
		book.firstResIdx = binary.BigEndian.Uint32(rec0[80:84])
	}

	// 获取书名（Record 0 偏移 84/88: full name offset / length）
	if headerEnd >= 92 {
		fullNameOffset := binary.BigEndian.Uint32(rec0[84:88])
		fullNameLength := binary.BigEndian.Uint32(rec0[88:92])
		if fullNameOffset > 0 && fullNameLength > 0 && uint64(fullNameOffset)+uint64(fullNameLength) <= uint64(len(rec0)) {
			book.title = string(rec0[fullNameOffset : fullNameOffset+fullNameLength])
		}
	}

	// First image record index (Record 0 偏移 108)
	if headerEnd >= 112 {
		book.firstImageIdx = binary.BigEndian.Uint32(rec0[108:112])
	}

	// HuffCDIC 记录索引和数量 (Record 0 偏移 112/116)
	if headerEnd >= 120 {
		book.huffRecordIdx = binary.BigEndian.Uint32(rec0[112:116])
		book.huffRecordCnt = binary.BigEndian.Uint32(rec0[116:120])
	}

	// KF8 FDST 流表偏移与流数量 (Record 0 偏移 192/196)
	if book.headerVersion >= 8 && headerEnd >= 200 {
		book.fdstOffset = binary.BigEndian.Uint32(rec0[192:196])
		book.fdstCount = binary.BigEndian.Uint32(rec0[196:200])
	}

	// Extra record data flags (Record 0 偏移 240..244，低 16 位有效)
	if headerEnd >= 244 {
		book.extraDataFlags = binary.BigEndian.Uint16(rec0[242:244])
	}

	// 解析 EXTH 扩展头（紧跟在 MOBI header 之后，即偏移 16 + mobiHeaderLen）
	if headerEnd+4 <= len(rec0) && string(rec0[headerEnd:headerEnd+4]) == mobiMagicEXTH {
		book.parseEXTH(rec0[headerEnd:])
	} else if exthOff := findEXTHMagic(rec0[mobiStart:]); exthOff >= 0 {
		book.parseEXTH(rec0[mobiStart+exthOff:])
	}

	// KF8 判断：headerVersion >= 8 或资源记录包含多个 HTML/XHTML 分片
	book.isKF8 = book.headerVersion >= 8 || book.detectKF8Spine()

	// 如果 PDB 头部名称有内容且 title 为空，使用 PDB 名称
	if book.title == "" {
		name := strings.TrimRight(string(book.pdbHeader.Name[:]), "\x00")
		book.title = strings.TrimSpace(name)
	}

	return nil
}

// detectKF8Spine 基于结构推断文件是否存在 KF8 spine。
// 核心判断：资源记录区域是否存在多个 HTML/XHTML 分片（构成阅读流）。
// kf8Boundary、headerVersion、mobiType 仅作辅助参考，不作为决定性依据。
func (book *mobiBook) detectKF8Spine() bool {
	// 确定资源记录起始索引
	startIdx := -1
	if book.firstImageIdx > 0 && int(book.firstImageIdx) < len(book.records) {
		startIdx = int(book.firstImageIdx)
	} else if book.firstResIdx > 0 && int(book.firstResIdx) < len(book.records) {
		startIdx = int(book.firstResIdx)
	} else if book.textRecCount > 0 && int(book.textRecCount)+1 < len(book.records) {
		startIdx = int(book.textRecCount) + 1
	}
	if startIdx <= 0 {
		return false
	}

	// 扫描资源记录，统计 HTML/XHTML 内容数量
	htmlCount := 0
	for i := startIdx; i < len(book.records) && i < startIdx+2000; i++ {
		recData, err := book.getRecordData(i)
		if err != nil || len(recData) < 16 {
			continue
		}
		if isHTMLResource(recData) {
			htmlCount++
			if htmlCount >= 3 {
				return true
			}
		}
	}
	return false
}

// isHTMLResource 检测记录数据是否为 HTML/XHTML 内容
func isHTMLResource(data []byte) bool {
	if len(data) < 16 {
		return false
	}
	// 跳过前导空白
	preview := data
	if len(preview) > 128 {
		preview = preview[:128]
	}
	s := string(preview)
	// 检查 XML/HTML 标记
	if strings.HasPrefix(s, "<?xml") || strings.HasPrefix(s, "<html") || strings.HasPrefix(s, "<!DOCTYPE") {
		return true
	}
	if strings.HasPrefix(s, "<") && (strings.Contains(s, "<html") || strings.Contains(s, "<head") || strings.Contains(s, "<body")) {
		return true
	}
	return false
}

// findEXTHMagic 在数据中扫描 "EXTH" 魔数，返回其偏移量，未找到返回 -1
func findEXTHMagic(data []byte) int {
	for i := 0; i+4 <= len(data); i++ {
		if data[i] == 'E' && data[i+1] == 'X' && data[i+2] == 'T' && data[i+3] == 'H' {
			return i
		}
	}
	return -1
}

// parseEXTH 解析 EXTH 扩展头部
func (book *mobiBook) parseEXTH(data []byte) {
	if len(data) < 12 {
		return
	}

	magic := string(data[0:4])
	if magic != mobiMagicEXTH {
		return
	}

	// headerLen := binary.BigEndian.Uint32(data[4:8])
	recordCount := binary.BigEndian.Uint32(data[8:12])

	offset := 12
	for i := uint32(0); i < recordCount && offset+8 <= len(data); i++ {
		recType := binary.BigEndian.Uint32(data[offset : offset+4])
		recLen := binary.BigEndian.Uint32(data[offset+4 : offset+8])

		if recLen < 8 || offset+int(recLen) > len(data) {
			break
		}

		recData := data[offset+8 : offset+int(recLen)]
		value := string(recData)

		switch recType {
		case exthAuthor:
			book.author = strings.TrimSpace(value)
		case exthPublisher:
			book.publisher = strings.TrimSpace(value)
		case exthDescription:
			book.description = strings.TrimSpace(value)
		case exthISBN:
			book.isbn = strings.TrimSpace(value)
		case exthSubject:
			if book.subject != "" {
				book.subject += ", "
			}
			book.subject += strings.TrimSpace(value)
		case exthDate:
			book.date = strings.TrimSpace(value)
		case exthTitle:
			if t := strings.TrimSpace(value); t != "" {
				book.title = t
			}
		case exthLanguage:
			book.language = strings.TrimSpace(value)
		case exthKF8Boundary:
			if len(recData) >= 4 {
				v := binary.BigEndian.Uint32(recData[0:4])
				if v != 0xFFFFFFFF {
					book.kf8Boundary = int(v)
				}
			}
		case exthCoverOffset:
			if len(recData) >= 4 {
				v := binary.BigEndian.Uint32(recData[0:4])
				if v != 0xFFFFFFFF {
					book.coverOffset = int(v)
				}
			}
		case exthThumbOffset:
			if len(recData) >= 4 {
				v := binary.BigEndian.Uint32(recData[0:4])
				if v != 0xFFFFFFFF {
					book.thumbOffset = int(v)
				}
			}
		}

		offset += int(recLen)
	}
}

// ============================================================
// 文本提取（PalmDOC / HuffCDIC 解压缩 + KF8 FDST 流切片）
// ============================================================

// extractText 提取并解压缩所有文本记录
func (book *mobiBook) extractText() error {
	if book.textRecCount == 0 {
		return fmt.Errorf("no text records found")
	}

	var huffDec *huffCDICDecoder
	if book.compression == palmDocHuffCDIC {
		var err error
		huffDec, err = newHuffCDICDecoder(book)
		if err != nil {
			return fmt.Errorf("init HuffCDIC decoder: %w", err)
		}
	}

	var textBuf bytes.Buffer
	textBuf.Grow(min(int(book.textLength), len(book.fileData)*2))

	for i := 1; i <= int(book.textRecCount); i++ {
		recData, err := book.getRecordData(i)
		if err != nil {
			log.Printf("[mobi] Warning: failed to read text record %d: %v", i, err)
			continue
		}

		// 在解压之前必须先剥离 MOBI 文本记录尾部的 trailing entries
		payload := stripTrailingEntries(recData, book.extraDataFlags)

		var decompressed []byte
		switch book.compression {
		case palmDocNoCompression:
			decompressed = payload
		case palmDocPalmDOC:
			decompressed = palmDocDecompress(payload)
		case palmDocHuffCDIC:
			decompressed, err = huffDec.decompress(payload)
			if err != nil {
				return fmt.Errorf("HuffCDIC decompress record %d: %w", i, err)
			}
		default:
			return fmt.Errorf("unsupported MOBI compression type: %d", book.compression)
		}

		// 去除尾部的 0x00 填充字节
		decompressed = trimTrailingNulls(decompressed)

		textBuf.Write(decompressed)
	}

	rawText := textBuf.Bytes()

	// KF8 文件使用 FDST 流表将 Flow 0（HTML 正文）与 Flow 1+（CSS/SVG 等）分离
	rawText = book.sliceKF8Flow0(rawText)

	// 根据编码转换为 UTF-8
	if book.encoding == mobiEncodingLatin1 || book.encoding == 0 {
		book.htmlContent = latin1ToUTF8(rawText)
	} else {
		// UTF-8 编码，直接使用
		book.htmlContent = string(rawText)
	}

	// 清理无效的 UTF-8 字符
	if !utf8.ValidString(book.htmlContent) {
		book.htmlContent = strings.ToValidUTF8(book.htmlContent, "")
	}

	return nil
}

// sliceKF8Flow0 解析 KF8 FDST 记录并仅保留 Flow 0（主 HTML 文本流），避免将 CSS/SVG 混入正文。
func (book *mobiBook) sliceKF8Flow0(rawText []byte) []byte {
	if book.fdstOffset == 0 || book.fdstOffset == 0xFFFFFFFF || int(book.fdstOffset) >= len(book.records) {
		return rawText
	}
	fdstRec, err := book.getRecordData(int(book.fdstOffset))
	if err != nil || len(fdstRec) < 20 || string(fdstRec[0:4]) != kf8ResourceMagicFDST {
		return rawText
	}
	flowCount := binary.BigEndian.Uint32(fdstRec[8:12])
	if flowCount == 0 {
		return rawText
	}
	start0 := binary.BigEndian.Uint32(fdstRec[12:16])
	end0 := binary.BigEndian.Uint32(fdstRec[16:20])
	if end0 > start0 && int(end0) <= len(rawText) {
		return rawText[start0:end0]
	}
	return rawText
}

// stripTrailingEntries 根据 Record 0 的 extraDataFlags 剥离压缩文本记录尾部的附加数据项。
// 遵循 Mobipocket/KF8 规范：先按高位到低位处理 bit 1..15（后向变长整数），最后处理 bit 0（多字节字符重叠）。
func stripTrailingEntries(data []byte, extraFlags uint16) []byte {
	if extraFlags == 0 || len(data) == 0 {
		return data
	}
	for flags := extraFlags >> 1; flags > 0; flags >>= 1 {
		if flags&1 != 0 {
			size := getTrailingEntrySize(data)
			if size <= 0 || size > len(data) {
				break
			}
			data = data[:len(data)-size]
		}
	}
	if extraFlags&1 != 0 && len(data) > 0 {
		size := int(data[len(data)-1]&0x03) + 1
		if size <= len(data) {
			data = data[:len(data)-size]
		}
	}
	return data
}

// getTrailingEntrySize 解析 MOBI 文本记录末尾的后向变长整数（最多 4 字节，首字节 bit 7 = 1）。
func getTrailingEntrySize(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	start := len(data) - 4
	if start < 0 {
		start = 0
	}
	size := 0
	for _, b := range data[start:] {
		if b&0x80 != 0 {
			size = 0
		}
		size = (size << 7) | int(b&0x7F)
	}
	return size
}

// ============================================================
// HuffCDIC 解压缩器（纯 Go 实现）
// ============================================================

type huffDict1Entry struct {
	codeLen uint8
	term    bool
	maxCode uint32
}

type huffDictEntry struct {
	data         []byte
	decompressed bool
	inProgress   bool
}

type huffCDICDecoder struct {
	dict1   [256]huffDict1Entry
	minCode [33]uint32
	maxCode [33]uint32
	dict    []huffDictEntry
}

func newHuffCDICDecoder(book *mobiBook) (*huffCDICDecoder, error) {
	if book.huffRecordIdx == 0 || book.huffRecordCnt < 2 {
		return nil, fmt.Errorf("missing HUFF/CDIC records (idx=%d, count=%d)", book.huffRecordIdx, book.huffRecordCnt)
	}
	if int(book.huffRecordIdx)+int(book.huffRecordCnt) > len(book.records) {
		return nil, fmt.Errorf("HUFF/CDIC record range out of bounds (idx=%d, count=%d, total=%d)",
			book.huffRecordIdx, book.huffRecordCnt, len(book.records))
	}

	huffRec, err := book.getRecordData(int(book.huffRecordIdx))
	if err != nil {
		return nil, fmt.Errorf("read HUFF record %d: %w", book.huffRecordIdx, err)
	}
	if len(huffRec) < 24 || string(huffRec[0:4]) != mobiMagicHUFF {
		return nil, fmt.Errorf("invalid HUFF record header")
	}

	off1 := int(binary.BigEndian.Uint32(huffRec[8:12]))
	off2 := int(binary.BigEndian.Uint32(huffRec[12:16]))
	if off1 < 0 || off1+256*4 > len(huffRec) {
		return nil, fmt.Errorf("HUFF dict1 out of bounds (off1=%d, len=%d)", off1, len(huffRec))
	}
	if off2 < 0 || off2+64*4 > len(huffRec) {
		return nil, fmt.Errorf("HUFF dict2 out of bounds (off2=%d, len=%d)", off2, len(huffRec))
	}

	dec := &huffCDICDecoder{}
	for i := 0; i < 256; i++ {
		v := binary.BigEndian.Uint32(huffRec[off1+i*4 : off1+(i+1)*4])
		codeLen := uint8(v & 0x1F)
		term := (v & 0x80) != 0
		maxCode := v >> 8
		if term {
			if codeLen == 0 || codeLen > 32 {
				return nil, fmt.Errorf("invalid HUFF dict1 codeLen %d at entry %d", codeLen, i)
			}
			shift := uint(32 - codeLen)
			maxCode = uint32(((uint64(maxCode) + 1) << shift) - 1)
		}
		dec.dict1[i] = huffDict1Entry{
			codeLen: codeLen,
			term:    term,
			maxCode: maxCode,
		}
	}

	for cl := uint(1); cl <= 32; cl++ {
		base := off2 + int(cl-1)*8
		mn := binary.BigEndian.Uint32(huffRec[base : base+4])
		mx := binary.BigEndian.Uint32(huffRec[base+4 : base+8])
		shift := 32 - cl
		dec.minCode[cl] = mn << shift
		dec.maxCode[cl] = uint32(((uint64(mx) + 1) << shift) - 1)
	}

	// 加载所有 CDIC 字典记录
	for rIdx := int(book.huffRecordIdx) + 1; rIdx < int(book.huffRecordIdx)+int(book.huffRecordCnt); rIdx++ {
		cdicRec, err := book.getRecordData(rIdx)
		if err != nil {
			return nil, fmt.Errorf("read CDIC record %d: %w", rIdx, err)
		}
		if len(cdicRec) < 16 || string(cdicRec[0:4]) != mobiMagicCDIC {
			return nil, fmt.Errorf("invalid CDIC record %d header", rIdx)
		}
		headerLen := int(binary.BigEndian.Uint32(cdicRec[4:8]))
		numPhrases := int(binary.BigEndian.Uint32(cdicRec[8:12]))
		codeBits := binary.BigEndian.Uint32(cdicRec[12:16])
		if codeBits > 20 {
			return nil, fmt.Errorf("invalid CDIC codeBits %d", codeBits)
		}
		remaining := numPhrases - len(dec.dict)
		if remaining <= 0 {
			break
		}
		n := 1 << codeBits
		if n > remaining {
			n = remaining
		}
		if headerLen < 16 || headerLen+n*2 > len(cdicRec) {
			return nil, fmt.Errorf("CDIC offset table out of bounds in record %d", rIdx)
		}
		for i := 0; i < n; i++ {
			relOff := int(binary.BigEndian.Uint16(cdicRec[headerLen+i*2 : headerLen+(i+1)*2]))
			entryPos := headerLen + relOff
			if entryPos+2 > len(cdicRec) {
				return nil, fmt.Errorf("CDIC entry %d out of bounds in record %d", i, rIdx)
			}
			blen := binary.BigEndian.Uint16(cdicRec[entryPos : entryPos+2])
			sliceLen := int(blen & 0x7FFF)
			if entryPos+2+sliceLen > len(cdicRec) {
				return nil, fmt.Errorf("CDIC slice %d out of bounds in record %d", i, rIdx)
			}
			dec.dict = append(dec.dict, huffDictEntry{
				data:         cdicRec[entryPos+2 : entryPos+2+sliceLen],
				decompressed: (blen & 0x8000) != 0,
			})
		}
	}

	if len(dec.dict) == 0 {
		return nil, fmt.Errorf("empty CDIC dictionary")
	}

	return dec, nil
}

func (dec *huffCDICDecoder) decompress(src []byte) ([]byte, error) {
	return dec.unpack(src, 0)
}

func (dec *huffCDICDecoder) unpack(src []byte, depth int) ([]byte, error) {
	if depth > 32 {
		return nil, fmt.Errorf("HuffCDIC recursion depth exceeded")
	}
	if len(src) == 0 {
		return nil, nil
	}

	buf := make([]byte, len(src)+8)
	copy(buf, src)

	var out bytes.Buffer
	out.Grow(len(src) * 2)

	bitsLeft := len(src) * 8
	pos := 0
	x := binary.BigEndian.Uint64(buf[0:8])
	n := 32

	for {
		if n <= 0 {
			pos += 4
			if pos+8 > len(buf) {
				break
			}
			x = binary.BigEndian.Uint64(buf[pos : pos+8])
			n += 32
		}

		code := uint32(x >> uint(n))
		e := dec.dict1[code>>24]
		codeLen := int(e.codeLen)
		maxCode := e.maxCode
		if !e.term {
			if codeLen < 1 {
				codeLen = 1
			}
			for codeLen < 32 && code < dec.minCode[codeLen] {
				codeLen++
			}
			maxCode = dec.maxCode[codeLen]
		}
		if codeLen <= 0 || codeLen > 32 {
			return nil, fmt.Errorf("invalid HuffCDIC codeLen %d", codeLen)
		}

		n -= codeLen
		bitsLeft -= codeLen
		if bitsLeft < 0 {
			break
		}

		dictIdx := int((maxCode - code) >> uint(32-codeLen))
		if dictIdx < 0 || dictIdx >= len(dec.dict) {
			return nil, fmt.Errorf("HuffCDIC dictionary index %d out of range (0-%d)", dictIdx, len(dec.dict)-1)
		}

		entry := &dec.dict[dictIdx]
		if !entry.decompressed {
			if entry.inProgress {
				return nil, fmt.Errorf("cyclic HuffCDIC dictionary entry %d", dictIdx)
			}
			entry.inProgress = true
			expanded, err := dec.unpack(entry.data, depth+1)
			entry.inProgress = false
			if err != nil {
				return nil, err
			}
			entry.data = expanded
			entry.decompressed = true
		}

		out.Write(entry.data)
	}

	return out.Bytes(), nil
}

// palmDocDecompress PalmDOC LZ77 解压缩
func palmDocDecompress(data []byte) []byte {
	var out bytes.Buffer
	i := 0
	dataLen := len(data)

	for i < dataLen {
		b := data[i]
		i++

		if b == 0 {
			// 字面量 0x00
			out.WriteByte(b)
		} else if b >= 1 && b <= 8 {
			// 接下来的 b 个字节是字面量
			count := int(b)
			for j := 0; j < count && i < dataLen; j++ {
				out.WriteByte(data[i])
				i++
			}
		} else if b >= 0x09 && b <= 0x7F {
			// 字面量字节
			out.WriteByte(b)
		} else if b >= 0x80 && b <= 0xBF {
			// LZ77 回溯引用：2 字节编码
			if i >= dataLen {
				break
			}
			next := data[i]
			i++

			// 距离和长度编码
			dist := (int(b)<<8 | int(next)) >> 3 & 0x7FF
			length := int(next)&0x07 + 3

			outBytes := out.Bytes()
			outLen := len(outBytes)
			for j := 0; j < length; j++ {
				pos := outLen - dist + j
				if pos >= 0 && pos < len(outBytes) {
					out.WriteByte(outBytes[pos])
					outBytes = out.Bytes()
				} else {
					out.WriteByte(' ')
				}
			}
		} else if b >= 0xC0 {
			// 空格 + 字符
			out.WriteByte(' ')
			out.WriteByte(b ^ 0x80)
		}
	}

	return out.Bytes()
}

// trimTrailingNulls 去除解压后末尾的 0x00 填充字节
func trimTrailingNulls(data []byte) []byte {
	for len(data) > 0 && data[len(data)-1] == 0 {
		data = data[:len(data)-1]
	}
	return data
}

// latin1ToUTF8 将 Latin-1 编码转换为 UTF-8
func latin1ToUTF8(data []byte) string {
	var buf strings.Builder
	buf.Grow(len(data))
	for _, b := range data {
		buf.WriteRune(rune(b))
	}
	return buf.String()
}

// ============================================================
// 图片资源提取
// ============================================================

func (book *mobiBook) extractImages() {
	// 确定图片记录的起始索引
	startIdx := -1
	if book.firstImageIdx > 0 && int(book.firstImageIdx) < len(book.records) {
		startIdx = int(book.firstImageIdx)
	} else if book.firstResIdx > 0 && int(book.firstResIdx) < len(book.records) {
		startIdx = int(book.firstResIdx)
	} else if book.textRecCount > 0 && int(book.textRecCount)+1 < len(book.records) {
		startIdx = int(book.textRecCount) + 1
	}

	if startIdx <= 0 {
		return
	}

	endIdx := len(book.records)
	if book.kf8Boundary > 0 && book.kf8Boundary < endIdx {
		endIdx = book.kf8Boundary
	}

	imgIndex := 0
	for i := startIdx; i < endIdx; i++ {
		recData, err := book.getRecordData(i)
		if err != nil {
			continue
		}

		// 检测图片类型
		mimeType := detectImageType(recData)
		if mimeType == "" {
			continue
		}

		book.images = append(book.images, mobiImage{
			index:        imgIndex,
			recordOffset: i - startIdx,
			data:         recData,
			mimeType:     mimeType,
		})
		imgIndex++
	}
}

func (book *mobiBook) findImageByRecordOffset(offset int) (mobiImage, bool) {
	for _, img := range book.images {
		if img.recordOffset == offset {
			return img, true
		}
	}
	return mobiImage{}, false
}

// detectImageType 通过魔数检测图片类型
func detectImageType(data []byte) string {
	if len(data) < 4 {
		return ""
	}

	// JPEG
	if data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "image/jpeg"
	}
	// PNG
	if data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G' {
		return "image/png"
	}
	// GIF
	if data[0] == 'G' && data[1] == 'I' && data[2] == 'F' {
		return "image/gif"
	}
	// BMP
	if data[0] == 'B' && data[1] == 'M' {
		return "image/bmp"
	}
	// WebP
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}

	return ""
}

// ============================================================
// 章节分割
// ============================================================

// mobiHTMLSplitRegex 用于分割 MOBI HTML 内容的正则
var mobiHTMLSplitRegex = regexp.MustCompile(`(?i)<mbp:pagebreak\s*/?>|<mbp:pagebreak[^>]*>`)

// mobiHTMLDocBoundaryRegex 用于按 KF8 多文档边界分割 HTML
var mobiHTMLDocBoundaryRegex = regexp.MustCompile(`(?i)(?:<!DOCTYPE[^>]*>\s*)?<html\b[^>]*>`)

// mobiHeadingRegex 用于提取章节标题
var mobiHeadingRegex = regexp.MustCompile(`(?is)<h[1-3][^>]*>(.*?)</h[1-3]>`)

// mobiClassTitleRegex 用于提取使用 <p class="title1/mulu/..."> 标记标题的 KF8 章节标题
var mobiClassTitleRegex = regexp.MustCompile(`(?is)<p[^>]*\bclass\s*=\s*["'][^"']*(?:title|heading|chapter|mulu|toc)[^"']*["'][^>]*>(.*?)</p>`)

// mobiKindleEmbedRegex 用于匹配 KF8 kindle:embed:XXXX 图片引用
var mobiKindleEmbedRegex = regexp.MustCompile(`(?i)(<img[^>]*\bsrc\s*=\s*["'])kindle:embed:([0-9a-zA-Z]+)(?:\?[^"']*)?(["'])`)

// mobiRecIndexRegex 用于匹配 MOBI6 recindex="NNNN" 图片引用
var mobiRecIndexRegex = regexp.MustCompile(`(?i)(<img[^>]*\s+)(?:src|recindex)\s*=\s*["'](\d+)["']`)

func (book *mobiBook) splitChapters() {
	html := book.htmlContent
	if html == "" {
		return
	}

	// 1. 尝试使用 <mbp:pagebreak> 分割（MOBI6 标准分页标记）
	parts := mobiHTMLSplitRegex.Split(html, -1)

	// 2. 没有 pagebreak 标记时，尝试按 KF8 多 XHTML 文档边界（<!DOCTYPE>/<html）分割
	if len(parts) <= 1 {
		parts = splitByHTMLDocs(html)
	}

	// 3. 仍无法分割时，尝试按 <h1>/<h2> 分割
	if len(parts) <= 1 {
		parts = splitByHeadings(html)
	}

	if len(parts) <= 1 {
		// 仍然无法分割，作为单一章节处理
		sanitized := sanitizeMobiHTML(html)
		textContent := extractTextFromXHTML(sanitized)
		if len(strings.TrimSpace(textContent)) == 0 && len(strings.TrimSpace(sanitized)) == 0 {
			return
		}
		book.chapters = []mobiChapter{{
			title:       book.title,
			htmlContent: sanitized,
			textContent: textContent,
		}}
		return
	}

	// 处理每个分割部分
	chapterIdx := 0
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if len(part) == 0 {
			continue
		}

		// 在 sanitize 移除 class 属性前先提取章节标题
		title := extractMobiChapterTitle(part)

		sanitized := sanitizeMobiHTML(part)
		textContent := extractTextFromXHTML(sanitized)
		if len(strings.TrimSpace(textContent)) == 0 {
			continue
		}

		chapterIdx++
		if title == "" {
			title = fmt.Sprintf("第 %d 章", chapterIdx)
		}

		book.chapters = append(book.chapters, mobiChapter{
			title:       title,
			htmlContent: sanitized,
			textContent: textContent,
		})
	}

	// 如果没有有效章节，将整个内容作为一个章节
	if len(book.chapters) == 0 {
		sanitized := sanitizeMobiHTML(html)
		textContent := extractTextFromXHTML(sanitized)
		if len(strings.TrimSpace(textContent)) > 0 {
			book.chapters = []mobiChapter{{
				title:       book.title,
				htmlContent: sanitized,
				textContent: textContent,
			}}
		}
	}
}

// extractMobiChapterTitle 从章节 HTML 片段中提取标题（依次尝试 <h1>-<h3> 与标题样式段落）。
func extractMobiChapterTitle(part string) string {
	cleanTitle := func(raw string) string {
		// 将 <br/> 替换为空格，避免多行标题拼接粘连
		s := regexp.MustCompile(`(?i)<br\s*/?>`).ReplaceAllString(raw, " ")
		s = htmlTagRegex.ReplaceAllString(s, "")
		s = decodeHTMLEntities(s)
		s = strings.Join(strings.Fields(s), " ")
		s = strings.TrimSpace(s)
		if len([]rune(s)) > 80 {
			return ""
		}
		return s
	}

	if m := mobiHeadingRegex.FindStringSubmatch(part); len(m) > 1 {
		if t := cleanTitle(m[1]); t != "" {
			return t
		}
	}
	for _, m := range mobiClassTitleRegex.FindAllStringSubmatch(part, 5) {
		if len(m) > 1 {
			if t := cleanTitle(m[1]); t != "" {
				return t
			}
		}
	}
	return ""
}

// splitByHTMLDocs 按 KF8 Flow 0 中多个 XHTML 文档边界分割章节。
func splitByHTMLDocs(html string) []string {
	locs := mobiHTMLDocBoundaryRegex.FindAllStringIndex(html, -1)
	if len(locs) < 2 {
		return []string{html}
	}

	var parts []string
	if locs[0][0] > 0 {
		prefix := strings.TrimSpace(html[:locs[0][0]])
		if len(strings.TrimSpace(extractTextFromXHTML(prefix))) > 20 {
			parts = append(parts, prefix)
		}
	}
	for i, loc := range locs {
		end := len(html)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		part := strings.TrimSpace(html[loc[0]:end])
		if len(part) > 0 {
			parts = append(parts, part)
		}
	}
	return parts
}

// splitByHeadings 按 <h1>/<h2> 标签分割 HTML
func splitByHeadings(html string) []string {
	// 查找所有 <h1> 或 <h2> 的位置
	headingRegex := regexp.MustCompile(`(?i)<h[12][^>]*>`)
	locs := headingRegex.FindAllStringIndex(html, -1)

	if len(locs) < 2 {
		return []string{html}
	}

	var parts []string
	for i, loc := range locs {
		var end int
		if i+1 < len(locs) {
			end = locs[i+1][0]
		} else {
			end = len(html)
		}
		part := html[loc[0]:end]
		if len(strings.TrimSpace(part)) > 0 {
			parts = append(parts, part)
		}
	}

	// 如果第一个 heading 之前有内容，也加入
	if len(locs) > 0 && locs[0][0] > 0 {
		prefix := html[:locs[0][0]]
		if len(strings.TrimSpace(extractTextFromXHTML(prefix))) > 50 {
			parts = append([]string{prefix}, parts...)
		}
	}

	return parts
}

// sanitizeMobiHTML 清理 MOBI/KF8 HTML 内容，使其适合在阅读器中渲染
func sanitizeMobiHTML(rawHTML string) string {
	html := rawHTML

	// 移除 MOBI 特有的标签
	mobiTagRegex := regexp.MustCompile(`(?i)</?mbp:[^>]*>`)
	html = mobiTagRegex.ReplaceAllString(html, "")

	// 移除 <guide>、<reference> 等导航标签
	guideRegex := regexp.MustCompile(`(?is)<guide[^>]*>.*?</guide>`)
	html = guideRegex.ReplaceAllString(html, "")

	// 移除 script, style, head, title, noscript 等非正文块
	for _, tag := range []string{"script", "style", "head", "title", "noscript"} {
		re := regexp.MustCompile(`(?is)<` + tag + `[^>]*>.*?</` + tag + `>`)
		html = re.ReplaceAllString(html, "")
	}

	// 移除 DOCTYPE、XML 声明以及 <html>/<body> 壳标签。
	// 注意：KF8 skeleton+fragment 格式中 <body></body> 为空、正文紧跟在 </html> 之后，
	// 因此直接剥离壳标签而不是用正则截取 <body>...</body>，可同时兼容 MOBI6 与 KF8。
	doctypeRegex := regexp.MustCompile(`(?is)<!DOCTYPE[^>]*>`)
	html = doctypeRegex.ReplaceAllString(html, "")
	xmlDeclRegex := regexp.MustCompile(`<\?[^?]*\?>`)
	html = xmlDeclRegex.ReplaceAllString(html, "")
	shellTagRegex := regexp.MustCompile(`(?i)</?(?:html|body)\b[^>]*>`)
	html = shellTagRegex.ReplaceAllString(html, "")

	// 移除 class/style/id/aid 等属性
	attrRegex := regexp.MustCompile(`\s+(class|style|id|aid|epub:type|xmlns[^=]*|data-AmznPageBreak)\s*=\s*"[^"]*"`)
	html = attrRegex.ReplaceAllString(html, "")
	attrRegex2 := regexp.MustCompile(`\s+(class|style|id|aid|epub:type|xmlns[^=]*|data-AmznPageBreak)\s*=\s*'[^']*'`)
	html = attrRegex2.ReplaceAllString(html, "")

	// 移除自闭合 meta/link
	selfCloseRegex := regexp.MustCompile(`(?i)<(meta|link)[^>]*/?>`)
	html = selfCloseRegex.ReplaceAllString(html, "")

	// 将 KF8 图片引用 kindle:embed:XXXX（1-based base32）转换为统一占位符 mobi-img-ref:<0-based-offset>
	html = mobiKindleEmbedRegex.ReplaceAllStringFunc(html, func(match string) string {
		parts := mobiKindleEmbedRegex.FindStringSubmatch(match)
		if len(parts) < 4 {
			return match
		}
		if idx, err := strconv.ParseInt(parts[2], 32, 64); err == nil && idx > 0 {
			return fmt.Sprintf("%smobi-img-ref:%d%s", parts[1], idx-1, parts[3])
		}
		return match
	})

	// 将 MOBI6 图片引用 recindex="NNNN"（1-based decimal）转换为统一占位符 mobi-img-ref:<0-based-offset>
	html = mobiRecIndexRegex.ReplaceAllStringFunc(html, func(match string) string {
		parts := mobiRecIndexRegex.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		if idx, err := strconv.Atoi(parts[2]); err == nil && idx > 0 {
			return fmt.Sprintf(`%ssrc="mobi-img-ref:%d"`, parts[1], idx-1)
		}
		return match
	})

	// 解码 HTML 实体
	html = decodeHTMLEntities(html)

	// 清理多余空行
	html = multiNewline.ReplaceAllString(html, "\n\n")

	return strings.TrimSpace(html)
}

// ============================================================
// MOBI 内容类型检测（漫画 vs 小说）
// ============================================================

// Use the images the reader can actually extract. HTML references alone
// cannot provide readable comic pages.
func (r *mobiReader) isImageHeavy() bool {
	imageCount, textLen := len(r.book.images), int(r.book.textLength)
	if imageCount > 0 && len(r.chapters) == 0 {
		return true
	}
	// textLength 包含 HTML 标记（<div><img src="..."/></div> 等），会大幅膨胀实际文本长度。
	// 漫画 AZW3 的 HTML 主要是 <img> 标签及少量包裹标签，每张图片约 300-600 字节 HTML；
	// 小说 AZW3 的 HTML 是大量段落文本，每张配图对应数千字符正文。
	// 因此使用分层阈值：
	//   - 图片数 >= 100：几乎一定是漫画卷（漫画通常 150-300 页）
	//   - 图片数 >= 20：每图平均文本 < 800 字符视为漫画
	//   - 图片数 >= 5：每图平均文本 < 200 字符视为漫画（严格模式，纯文字+少量插图）
	if imageCount >= 100 {
		return true
	}
	if imageCount >= 20 && textLen/imageCount < 800 {
		return true
	}
	if imageCount >= 5 && textLen/imageCount < 200 {
		return true
	}

	return false
}

// ============================================================
// MOBI 元数据提取
// ============================================================

// MobiMetadata MOBI 文件的元数据
type MobiMetadata struct {
	Title       string
	Author      string
	Publisher   string
	Description string
	ISBN        string
	Genre       string
	Date        string
	Language    string
}

// ExtractMobiMetadata 从 MOBI/AZW3 文件中提取元数据
func ExtractMobiMetadata(filePath string) (*MobiMetadata, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	book := &mobiBook{
		filePath:    filePath,
		fileData:    data,
		kf8Boundary: -1,
		coverOffset: -1,
		thumbOffset: -1,
	}

	if err := book.parsePDBHeader(); err != nil {
		return nil, err
	}
	if err := book.parsePDBRecords(); err != nil {
		return nil, err
	}
	if err := book.parseRecord0(); err != nil {
		return nil, err
	}

	return &MobiMetadata{
		Title:       book.title,
		Author:      book.author,
		Publisher:   book.publisher,
		Description: book.description,
		ISBN:        book.isbn,
		Genre:       book.subject,
		Date:        book.date,
		Language:    book.language,
	}, nil
}

// ============================================================
// MOBI 封面图片提取（用于缩略图）
// ============================================================

// ExtractMobiCoverImage 从 MOBI/AZW3 文件中提取封面图片
func ExtractMobiCoverImage(filePath string) ([]byte, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	book := &mobiBook{
		filePath:    filePath,
		fileData:    data,
		kf8Boundary: -1,
		coverOffset: -1,
		thumbOffset: -1,
	}

	if err := book.parsePDBHeader(); err != nil {
		return nil, err
	}
	if err := book.parsePDBRecords(); err != nil {
		return nil, err
	}
	if err := book.parseRecord0(); err != nil {
		return nil, err
	}

	// 提取第一张图片作为封面
	// 尝试多种起始索引
	coverStartIdx := -1
	if book.firstImageIdx > 0 && int(book.firstImageIdx) < len(book.records) {
		coverStartIdx = int(book.firstImageIdx)
	} else if book.firstResIdx > 0 && int(book.firstResIdx) < len(book.records) {
		coverStartIdx = int(book.firstResIdx)
	} else if book.textRecCount > 0 && int(book.textRecCount)+1 < len(book.records) {
		coverStartIdx = int(book.textRecCount) + 1
	}

	if coverStartIdx > 0 {
		endIdx := len(book.records)
		if book.kf8Boundary > 0 && book.kf8Boundary < endIdx {
			endIdx = book.kf8Boundary
		}
		// 优先使用 EXTH 201 (coverOffset) 和 EXTH 202 (thumbOffset) 指定的封面记录
		for _, off := range []int{book.coverOffset, book.thumbOffset} {
			if off >= 0 && coverStartIdx+off < endIdx {
				if recData, err := book.getRecordData(coverStartIdx + off); err == nil && detectImageType(recData) != "" {
					return recData, nil
				}
			}
		}
		for i := coverStartIdx; i < endIdx; i++ {
			recData, err := book.getRecordData(i)
			if err != nil {
				continue
			}
			if detectImageType(recData) != "" {
				return recData, nil
			}
		}
	}

	return nil, fmt.Errorf("no cover image found in MOBI file")
}

// ============================================================
// zlib 解压辅助（用于某些 KF8 资源）
// ============================================================

func zlibDecompress(data []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// ============================================================
// MOBI Reader 接口适配（供 archive 包的其他函数使用）
// ============================================================

// GetMobiChapterTitles 获取 MOBI Reader 的章节标题
func GetMobiChapterTitles(r Reader) []string {
	if mr, ok := r.(*mobiReader); ok {
		return mr.GetChapterTitles()
	}
	return nil
}

// GetMobiCoverImage 从 MOBI Reader 获取封面图片
func GetMobiCoverImage(r Reader) ([]byte, error) {
	if mr, ok := r.(*mobiReader); ok {
		return mr.GetCoverImage()
	}
	return nil, fmt.Errorf("not a MOBI reader")
}

// CountMobiEmbeddedImages 返回 MOBI 内嵌图片数量。
func CountMobiEmbeddedImages(r Reader) int {
	if _, converted := r.(*epubReader); converted {
		return len(ListEpubEmbeddedImages(r))
	}
	if mr, ok := r.(*mobiReader); ok && mr.book != nil {
		return len(mr.book.images)
	}
	return 0
}

// GetMobiEmbeddedImageData 按索引提取 MOBI 内嵌图片。
func GetMobiEmbeddedImageData(r Reader, index int) ([]byte, string, error) {
	if _, converted := r.(*epubReader); converted {
		images := ListEpubEmbeddedImages(r)
		if index < 0 || index >= len(images) {
			return nil, "", fmt.Errorf("converted MOBI image index %d out of range", index)
		}
		return GetEpubEmbeddedImageData(r, images[index])
	}
	mr, ok := r.(*mobiReader)
	if !ok || mr.book == nil {
		return nil, "", fmt.Errorf("not a MOBI reader")
	}
	if index < 0 || index >= len(mr.book.images) {
		return nil, "", fmt.Errorf("image index %d out of range (0-%d)", index, len(mr.book.images)-1)
	}
	img := mr.book.images[index]
	mime := img.mimeType
	if mime == "" {
		mime = "image/jpeg"
	}
	return img.data, mime, nil
}

// ListMobiEmbeddedImages 返回 MOBI 内嵌图片的虚拟 entry 名称列表。
// MOBI 的图片按索引访问而非路径，这里用 "mobi-img://0", "mobi-img://1" 格式标识。
func ListMobiEmbeddedImages(r Reader) []string {
	images := make([]string, CountMobiEmbeddedImages(r))
	for i := range images {
		images[i] = fmt.Sprintf("mobi-img://%d", i)
	}
	return images
}
