package archive

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestIsGeneratedPDFTextCover(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "pdf.webp")
	pdfData, _, err := generateTextCover("book.pdf", "pdf-book", dir, pdfPath)
	if err != nil {
		t.Fatalf("generate PDF text cover: %v", err)
	}
	if !isGeneratedPDFTextCover(pdfData) {
		t.Fatal("generated PDF fallback was not recognized")
	}

	txtPath := filepath.Join(dir, "txt.webp")
	txtData, _, err := generateTextCover("book.txt", "txt-book", dir, txtPath)
	if err != nil {
		t.Fatalf("generate TXT text cover: %v", err)
	}
	if isGeneratedPDFTextCover(txtData) {
		t.Fatal("TXT fallback was incorrectly recognized as PDF fallback")
	}

	var unrelated bytes.Buffer
	if err := png.Encode(&unrelated, image.NewRGBA(image.Rect(0, 0, 400, 560))); err != nil {
		t.Fatalf("encode unrelated PNG: %v", err)
	}
	if isGeneratedPDFTextCover(unrelated.Bytes()) {
		t.Fatal("unrelated PNG was incorrectly recognized as PDF fallback")
	}
}

func TestClearLegacyPDFTextCoverCache(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "pdf_400x560.webp")
	if _, _, err := generateTextCover("book.pdf", "pdf-book", dir, pdfPath); err != nil {
		t.Fatalf("generate PDF text cover: %v", err)
	}

	txtPath := filepath.Join(dir, "txt_400x560.webp")
	if _, _, err := generateTextCover("book.txt", "txt-book", dir, txtPath); err != nil {
		t.Fatalf("generate TXT text cover: %v", err)
	}

	otherPath := filepath.Join(dir, "other_400x560.webp")
	var unrelated bytes.Buffer
	if err := png.Encode(&unrelated, image.NewRGBA(image.Rect(0, 0, 400, 560))); err != nil {
		t.Fatalf("encode unrelated PNG: %v", err)
	}
	if err := os.WriteFile(otherPath, unrelated.Bytes(), 0o644); err != nil {
		t.Fatalf("write unrelated cover: %v", err)
	}

	removed, err := clearLegacyPDFTextCoverCache(dir)
	if err != nil {
		t.Fatalf("clear cache: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(pdfPath); !os.IsNotExist(err) {
		t.Fatalf("PDF fallback still exists, stat err = %v", err)
	}
	for _, path := range []string{txtPath, otherPath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("non-PDF cover %s was removed: %v", filepath.Base(path), err)
		}
	}
}

func TestRunLegacyPDFTextCoverRecoveryMarkerAndSkip(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "pdf_400x560.webp")
	if _, _, err := generateTextCover("book.pdf", "pdf-book", dir, pdfPath); err != nil {
		t.Fatalf("generate PDF text cover: %v", err)
	}

	removed, skipped, err := runLegacyPDFTextCoverRecovery(dir)
	if err != nil {
		t.Fatalf("first recovery run failed: %v", err)
	}
	if skipped {
		t.Fatal("first recovery run should not be skipped")
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(pdfPath); !os.IsNotExist(err) {
		t.Fatalf("PDF fallback still exists after first run, stat err = %v", err)
	}
	markerPath := legacyPDFCoverRecoveryMarkerPath(dir)
	if _, err := os.Stat(markerPath); err != nil {
		t.Fatalf("expected marker file %s to exist after clean run: %v", markerPath, err)
	}

	// Write a second PDF fallback after marker creation; subsequent runs must skip scanning.
	laterPDFPath := filepath.Join(dir, "later_pdf_400x560.webp")
	if _, _, err := generateTextCover("later.pdf", "later-pdf", dir, laterPDFPath); err != nil {
		t.Fatalf("generate second PDF text cover: %v", err)
	}

	removed, skipped, err = runLegacyPDFTextCoverRecovery(dir)
	if err != nil {
		t.Fatalf("second recovery run failed: %v", err)
	}
	if !skipped {
		t.Fatal("second recovery run should be skipped when marker file exists")
	}
	if removed != 0 {
		t.Fatalf("removed = %d, want 0 when skipped", removed)
	}
	if _, err := os.Stat(laterPDFPath); err != nil {
		t.Fatalf("expected skipped recovery run not to touch later cover: %v", err)
	}
}

func TestRunLegacyPDFTextCoverRecoveryNoMarkerOnReadError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission test requires non-root user")
	}

	dir := t.TempDir()
	unreadablePath := filepath.Join(dir, "unreadable.webp")
	if err := os.WriteFile(unreadablePath, []byte("not-readable"), 0o000); err != nil {
		t.Fatalf("write unreadable file: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(unreadablePath, 0o644)
	})

	_, skipped, err := runLegacyPDFTextCoverRecovery(dir)
	if err == nil {
		t.Fatal("expected error when thumbnail file is unreadable")
	}
	if skipped {
		t.Fatal("expected run not to be skipped")
	}
	if _, statErr := os.Stat(legacyPDFCoverRecoveryMarkerPath(dir)); !os.IsNotExist(statErr) {
		t.Fatalf("marker file should not be written when recovery encounters errors, stat err = %v", statErr)
	}
}

func TestStartLegacyPDFTextCoverRecoveryAsyncAndIdempotent(t *testing.T) {
	dataDir := t.TempDir()
	thumbDir := filepath.Join(dataDir, "thumbnails")
	if err := os.MkdirAll(thumbDir, 0o755); err != nil {
		t.Fatalf("mkdir thumbnails: %v", err)
	}
	t.Setenv("DATA_DIR", dataDir)

	pdfPath := filepath.Join(thumbDir, "legacy_pdf.webp")
	if _, _, err := generateTextCover("legacy.pdf", "legacy-pdf", thumbDir, pdfPath); err != nil {
		t.Fatalf("generate PDF text cover: %v", err)
	}

	legacyPDFCoverRecoveryOnce = sync.Once{}
	t.Cleanup(func() {
		legacyPDFCoverRecoveryOnce = sync.Once{}
	})

	StartLegacyPDFTextCoverRecovery()
	// Calling a second time must be a safe no-op due to sync.Once.
	StartLegacyPDFTextCoverRecovery()

	markerPath := legacyPDFCoverRecoveryMarkerPath(thumbDir)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(markerPath); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(markerPath); err != nil {
		t.Fatalf("expected async recovery to write marker file: %v", err)
	}
	if _, err := os.Stat(pdfPath); !os.IsNotExist(err) {
		t.Fatalf("expected async recovery to remove legacy PDF cover, stat err = %v", err)
	}
}
