package archive

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// buildSyntheticHuffCDICAZW3 builds a valid KF8/AZW3 file using HuffCDIC compression,
// trailing data entries (extraDataFlags=0x3), FDST Flow 0 + Flow 1 CSS, EXTH metadata,
// coverOffset, and embedded JPEG images.
func buildSyntheticHuffCDICAZW3(t *testing.T, flow0HTML, flow1CSS string) []byte {
	t.Helper()

	// Build a minimal 8-bit fixed-width HuffCDIC table mapping every byte value 0..255
	// directly to CDIC entry 0..255, plus entry 256 as a recursive (flag=0) entry that
	// expands to "<p>" (testing recursive CDIC expansion).
	// For 8-bit codes: code = b (0..255), codelen = 8, term = true.
	// In HuffCDIC decoding: dictIdx = (maxCode - code) >> (32 - 8) = maxCode_unshifted - b.
	// If we set maxCode_unshifted = 255 for all dict1 entries (codelen=8, term=true),
	// then dictIdx = 255 - b, so byte b encodes CDIC entry (255 - b).
	huffRec := make([]byte, 24+256*4+64*4)
	copy(huffRec[0:4], "HUFF")
	binary.BigEndian.PutUint32(huffRec[4:8], 24)
	binary.BigEndian.PutUint32(huffRec[8:12], 24)        // off1
	binary.BigEndian.PutUint32(huffRec[12:16], 24+256*4) // off2
	for i := 0; i < 256; i++ {
		// codelen=8, term=0x80, maxcode=255
		v := (uint32(255) << 8) | 0x80 | 8
		binary.BigEndian.PutUint32(huffRec[24+i*4:24+(i+1)*4], v)
	}

	// CDIC dictionary: 256 entries.
	// Entry 255-b holds literal byte b, EXCEPT entry 0 (which corresponds to code byte 255)
	// is recursive (flag=0) and references code bytes for literal "<p>".
	// To keep every byte 0..254 encodable directly (all ASCII/UTF-8 bytes we use are < 0xFF),
	// reserve code 0xFF -> entry 0 -> recursive expansion of [255-'<', 255-'p', 255-'>'].
	var cdicBuf bytes.Buffer
	header := make([]byte, 16)
	copy(header[0:4], "CDIC")
	binary.BigEndian.PutUint32(header[4:8], 16)   // headerLen
	binary.BigEndian.PutUint32(header[8:12], 256) // numPhrases
	binary.BigEndian.PutUint32(header[12:16], 8)  // codeBits (2^8 = 256)
	cdicBuf.Write(header)

	offsetTable := make([]byte, 256*2)
	var dataArea bytes.Buffer
	for idx := 0; idx < 256; idx++ {
		relOff := 256*2 + dataArea.Len()
		binary.BigEndian.PutUint16(offsetTable[idx*2:(idx+1)*2], uint16(relOff))
		if idx == 0 {
			// Recursive entry (bit 15 = 0) encoding "<p>"
			payload := []byte{byte(255 - '<'), byte(255 - 'p'), byte(255 - '>')}
			var blen [2]byte
			binary.BigEndian.PutUint16(blen[:], uint16(len(payload)))
			dataArea.Write(blen[:])
			dataArea.Write(payload)
		} else {
			b := byte(idx)
			var blen [2]byte
			binary.BigEndian.PutUint16(blen[:], 0x8000|1)
			dataArea.Write(blen[:])
			dataArea.WriteByte(b)
		}
	}
	cdicBuf.Write(offsetTable)
	cdicBuf.Write(dataArea.Bytes())
	cdicRec := cdicBuf.Bytes()

	// Encode fullText = flow0HTML + flow1CSS using our HuffCDIC dictionary
	// Replace occurrences of "<p>" with 0xFF to exercise recursive CDIC expansion!
	fullText := append([]byte(flow0HTML), []byte(flow1CSS)...)
	var encoded bytes.Buffer
	for i := 0; i < len(fullText); {
		if i+3 <= len(fullText) && string(fullText[i:i+3]) == "<p>" {
			encoded.WriteByte(0xFF)
			i += 3
			continue
		}
		encoded.WriteByte(255 - fullText[i])
		i++
	}
	// Append trailing entries matching extraDataFlags = 0x3 (MOBI spec order: bit 0 innermost, bit 1..15 outermost):
	// First bit 0 multibyte overlap (2 bytes: [0xCC, 0x01] where (0x01 & 3)+1 = 2),
	// then bit 1 trailing entry (3 bytes: [0xAA, 0xBB, 0x83] where 0x83 = varint 3).
	textRec := append(encoded.Bytes(), 0xCC, 0x01, 0xAA, 0xBB, 0x83)

	// FDST record (2 flows: Flow 0 = HTML, Flow 1 = CSS)
	fdstRec := make([]byte, 12+2*8)
	copy(fdstRec[0:4], "FDST")
	binary.BigEndian.PutUint32(fdstRec[4:8], 12)
	binary.BigEndian.PutUint32(fdstRec[8:12], 2)
	binary.BigEndian.PutUint32(fdstRec[12:16], 0)
	binary.BigEndian.PutUint32(fdstRec[16:20], uint32(len(flow0HTML)))
	binary.BigEndian.PutUint32(fdstRec[20:24], uint32(len(flow0HTML)))
	binary.BigEndian.PutUint32(fdstRec[24:28], uint32(len(fullText)))

	// Two JPEG image records: img0 (small icon), img1 (actual cover via EXTH 201 = 1)
	img0 := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x01, 0xFF, 0xD9}
	img1 := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x02, 0xAA, 0xBB, 0xFF, 0xD9}

	// Build EXTH header
	var exthRecords bytes.Buffer
	writeExth := func(recType uint32, val []byte) {
		var hdr [8]byte
		binary.BigEndian.PutUint32(hdr[0:4], recType)
		binary.BigEndian.PutUint32(hdr[4:8], uint32(8+len(val)))
		exthRecords.Write(hdr[:])
		exthRecords.Write(val)
	}
	writeExth(exthAuthor, []byte("Hermann Hesse"))
	writeExth(exthPublisher, []byte("Test Press"))
	writeExth(exthTitle, []byte("玻璃球游戏"))
	writeExth(exthLanguage, []byte("zh-CN"))
	var coverOff [4]byte
	binary.BigEndian.PutUint32(coverOff[:], 1) // img1
	writeExth(exthCoverOffset, coverOff[:])

	exthHeader := make([]byte, 12)
	copy(exthHeader[0:4], "EXTH")
	binary.BigEndian.PutUint32(exthHeader[4:8], uint32(12+exthRecords.Len()))
	binary.BigEndian.PutUint32(exthHeader[8:12], 5)
	exthBytes := append(exthHeader, exthRecords.Bytes()...)

	// Record layout:
	// 0: rec0
	// 1: textRec
	// 2: huffRec
	// 3: cdicRec
	// 4: fdstRec
	// 5: img0 (firstImageIdx = 5)
	// 6: img1 (coverOffset = 1 -> rec 6)
	mobiHdrLen := uint32(256)
	rec0 := make([]byte, 16+int(mobiHdrLen))
	// PalmDOC header
	binary.BigEndian.PutUint16(rec0[0:2], palmDocHuffCDIC)
	binary.BigEndian.PutUint32(rec0[4:8], uint32(len(flow0HTML)))
	binary.BigEndian.PutUint16(rec0[8:10], 1)
	binary.BigEndian.PutUint16(rec0[10:12], 4096)
	binary.BigEndian.PutUint16(rec0[12:14], 0)
	// MOBI header
	copy(rec0[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec0[20:24], mobiHdrLen)
	binary.BigEndian.PutUint32(rec0[24:28], mobiTypeMobipocket)
	binary.BigEndian.PutUint32(rec0[28:32], mobiEncodingUTF8)
	binary.BigEndian.PutUint32(rec0[36:40], 8) // KF8
	binary.BigEndian.PutUint32(rec0[80:84], 2) // firstNonBookIndex
	binary.BigEndian.PutUint32(rec0[108:112], 5)
	binary.BigEndian.PutUint32(rec0[112:116], 2) // huffRecordIdx
	binary.BigEndian.PutUint32(rec0[116:120], 2) // huffRecordCnt (HUFF + CDIC)
	binary.BigEndian.PutUint32(rec0[128:132], 0x50)
	binary.BigEndian.PutUint32(rec0[192:196], 4) // fdstOffset
	binary.BigEndian.PutUint32(rec0[196:200], 2) // fdstCount
	binary.BigEndian.PutUint16(rec0[242:244], 0x0003)

	rec0 = append(rec0, exthBytes...)

	records := [][]byte{rec0, textRec, huffRec, cdicRec, fdstRec, img0, img1}
	out := make([]byte, 78+8*len(records)+2)
	copy(out[0:32], "GlassBeadGame")
	copy(out[60:68], "BOOKMOBI")
	binary.BigEndian.PutUint16(out[76:78], uint16(len(records)))
	for i, rec := range records {
		binary.BigEndian.PutUint32(out[78+8*i:82+8*i], uint32(len(out)))
		out = append(out, rec...)
	}
	return out
}

func TestMobiHuffCDICAndKF8Parsing(t *testing.T) {
	flow0 := strings.Join([]string{
		`<!DOCTYPE html><html xmlns="http://www.w3.org/1999/xhtml"><head><title>玻璃球游戏</title></head><body aid="0"></body></html>`,
		`<p class="title1" aid="1">译本序</p><p>这是第一章正文内容。</p>`,
		`<!DOCTYPE html><html xmlns="http://www.w3.org/1999/xhtml"><head><title>玻璃球游戏</title></head><body aid="2"></body></html>`,
		`<p class="title1" aid="3">引言</p><p>第二章正文内容。</p><p><img src="kindle:embed:0002?mime=image/jpeg" alt="cover"/></p>`,
	}, "\n")
	flow1CSS := `body { font-size: 1em; } .title1 { font-weight: bold; }`

	raw := buildSyntheticHuffCDICAZW3(t, flow0, flow1CSS)
	fp := filepath.Join(t.TempDir(), "test.azw3")
	if err := os.WriteFile(fp, raw, 0644); err != nil {
		t.Fatal(err)
	}

	reader, err := newNativeMobiReader(fp)
	if err != nil {
		t.Fatalf("newNativeMobiReader failed: %v", err)
	}
	defer reader.Close()

	// Verify EXTH metadata
	meta, err := ExtractMobiMetadata(fp)
	if err != nil {
		t.Fatalf("ExtractMobiMetadata failed: %v", err)
	}
	if meta.Title != "玻璃球游戏" || meta.Author != "Hermann Hesse" || meta.Publisher != "Test Press" || meta.Language != "zh-CN" {
		t.Fatalf("unexpected metadata: %+v", meta)
	}

	// Verify cover uses EXTH 201 (coverOffset=1 -> img1)
	cover, err := ExtractMobiCoverImage(fp)
	if err != nil {
		t.Fatalf("ExtractMobiCoverImage failed: %v", err)
	}
	if len(cover) != 10 || cover[5] != 0x02 {
		t.Fatalf("expected img1 cover via EXTH 201, got len=%d bytes=%x", len(cover), cover)
	}

	// Verify chapters split cleanly across KF8 HTML documents & Flow 1 CSS excluded
	entries := reader.ListEntries()
	if len(entries) != 2 {
		t.Fatalf("expected 2 chapters, got %d: %+v (html=%q)", len(entries), reader.GetChapterTitles(), reader.book.htmlContent)
	}
	titles := reader.GetChapterTitles()
	if titles[0] != "译本序" || titles[1] != "引言" {
		t.Fatalf("unexpected chapter titles: %+v", titles)
	}

	SetEpubComicID(reader, "comic-123")
	ch0, err := reader.ExtractEntry(entries[0].Name)
	if err != nil {
		t.Fatalf("extract ch0: %v", err)
	}
	if !strings.Contains(string(ch0), "这是第一章正文内容。") {
		t.Fatalf("ch0 missing expected text: %q", string(ch0))
	}
	if strings.Contains(string(ch0), "font-size") {
		t.Fatalf("ch0 leaked Flow 1 CSS: %q", string(ch0))
	}

	ch1, err := reader.ExtractEntry(entries[1].Name)
	if err != nil {
		t.Fatalf("extract ch1: %v", err)
	}
	if !strings.Contains(string(ch1), "第二章正文内容。") {
		t.Fatalf("ch1 missing expected text: %q", string(ch1))
	}
	if strings.Contains(string(ch1), "font-weight") {
		t.Fatalf("ch1 leaked Flow 1 CSS: %q", string(ch1))
	}
	if !strings.Contains(string(ch1), `/api/comics/comic-123/epub-resource/mobi-image-1`) {
		t.Fatalf("ch1 did not rewrite kindle:embed image URL: %q", string(ch1))
	}

	// Verify embedded resource extraction via GetEpubResourceData
	imgData, mimeType, err := GetEpubResourceData(reader, "mobi-image-1")
	if err != nil {
		t.Fatalf("GetEpubResourceData failed: %v", err)
	}
	if mimeType != "image/jpeg" || len(imgData) != 10 || imgData[5] != 0x02 {
		t.Fatalf("unexpected resource image: mime=%s len=%d bytes=%x", mimeType, len(imgData), imgData)
	}
}

func TestStripTrailingEntries(t *testing.T) {
	// No flags -> untouched
	in := []byte("hello")
	if got := stripTrailingEntries(in, 0); !bytes.Equal(got, in) {
		t.Fatalf("flags=0: got %x, want %x", got, in)
	}

	// Bit 0 only: last byte 0x02 -> strip (2 & 3) + 1 = 3 bytes
	inBit0 := []byte{'a', 'b', 'c', 0x10, 0x20, 0x02}
	if got := stripTrailingEntries(inBit0, 0x01); string(got) != "abc" {
		t.Fatalf("flags=0x1: got %q, want %q", got, "abc")
	}

	// Bit 0 (innermost, 1 byte: 0x00) + Bit 1 (outermost, 2-byte varint = 130 -> 0x81, 0x02)
	payload := []byte("payload")
	trailingBit1 := make([]byte, 130)
	trailingBit1[128] = 0x81
	trailingBit1[129] = 0x02
	combined := append(append([]byte{}, payload...), 0x00) // bit 0 strips (0&3)+1 = 1 byte
	combined = append(combined, trailingBit1...)
	if got := stripTrailingEntries(combined, 0x03); !bytes.Equal(got, payload) {
		t.Fatalf("flags=0x3: got %q (len=%d), want %q", got, len(got), payload)
	}
}

func TestHuffCDICRejectsCyclicDictionary(t *testing.T) {
	dec := &huffCDICDecoder{
		dict: []huffDictEntry{
			{data: []byte{0x00}, decompressed: false}, // self-reference
		},
	}
	// Map code byte 0x00 -> codelen 8, term=true, maxcode=0 -> dictIdx = (0x00FFFFFF - 0x00xxxxxx) >> 24 = 0
	dec.dict1[0] = huffDict1Entry{codeLen: 8, term: true, maxCode: 0x00FFFFFF}

	if _, err := dec.decompress([]byte{0x00}); err == nil || !strings.Contains(err.Error(), "cyclic") {
		t.Fatalf("expected cyclic error, got: %v", err)
	}
}

func TestMobiRealFileFromEnv(t *testing.T) {
	fp := os.Getenv("MOBI_TEST_FILE")
	if fp == "" {
		t.Skip("MOBI_TEST_FILE not set")
	}

	r, err := NewReader(fp)
	if err != nil {
		t.Fatalf("NewReader(%s) failed: %v", fp, err)
	}
	defer r.Close()

	SetEpubComicID(r, "test-id")
	meta, err := ExtractMobiMetadata(fp)
	if err != nil {
		t.Fatalf("ExtractMobiMetadata failed: %v", err)
	}
	cover, coverErr := ExtractMobiCoverImage(fp)
	entries := r.ListEntries()
	titles := GetMobiChapterTitles(r)
	imgCount := CountMobiEmbeddedImages(r)
	mr, _ := r.(*mobiReader)
	imageHeavy := mr != nil && mr.isImageHeavy()

	t.Logf("File: %s", fp)
	t.Logf("Metadata: title=%q author=%q publisher=%q date=%q lang=%q", meta.Title, meta.Author, meta.Publisher, meta.Date, meta.Language)
	t.Logf("Cover: err=%v len=%d", coverErr, len(cover))
	t.Logf("Chapters: %d, EmbeddedImages: %d, isImageHeavy: %v", len(entries), imgCount, imageHeavy)
	for i, title := range titles {
		if i < 15 {
			data, err := r.ExtractEntry(entries[i].Name)
			if err != nil {
				t.Errorf("ExtractEntry(%d) failed: %v", i, err)
				continue
			}
			preview := string(data)
			if len([]rune(preview)) > 80 {
				preview = string([]rune(preview)[:80])
			}
			t.Logf("  ch[%d] %q (%d bytes): %q", i, title, len(data), preview)
		}
	}
}
