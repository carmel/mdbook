package main

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/carmel/mdbook/implementations/go/mdb"
	"github.com/klauspost/compress/zstd"
)

func TestUnpackEpub(t *testing.T) {
	if err := mdb.UnpackEpub("伊索寓言.epub", "output"); err != nil {
		fmt.Fprintln(os.Stderr, "conversion failed:", err)
		os.Exit(1)
	}
}

func TestPack(t *testing.T) {
	var manifest mdb.Manifest
	var manifestData []byte
	var err error

	manifestPath := filepath.Join("output", "manifest.yaml")
	manifestData, err = os.ReadFile(manifestPath)
	if err != nil {
		manifestPath = filepath.Join("output", "manifest.yml")
		manifestData, err = os.ReadFile(manifestPath)
		if err != nil {
			fmt.Println("manifest not found: need manifest.yaml or manifest.yml")
		}
		fmt.Println("Using manifest.yml")
	} else {
		fmt.Println("Using manifest.yaml")
	}

	// Parse YAML manifest
	manifest, err = mdb.ParseAndValidateManifest(manifestData, mdb.Limits{})
	if err != nil {
		fmt.Println("failed to parse manifest:", err)
	}

	// Create output file
	outFile, err := os.Create("伊索寓言.mdb")
	if err != nil {
		fmt.Println("failed to create output file: %w", err)
	}
	defer outFile.Close()

	// Create writer
	w := mdb.NewWriter(outFile, mdb.WithChecksums(true))
	if err := w.SetManifest(manifest); err != nil {
		fmt.Println("failed to set manifest: %w", err)
	}

	// Add summary
	if manifest.Book.Summary != "" {
		summaryPath := filepath.Join("output", manifest.Book.Summary)
		summaryFile, err := os.Open(summaryPath)
		if err != nil {
			fmt.Println("failed to open summary: %w", err)
		}
		if err := w.SetSummary(summaryFile); err != nil {
			summaryFile.Close()
			fmt.Println("failed to add summary: %w", err)
		}
		summaryFile.Close()
		fmt.Printf("Added: %s\n", manifest.Book.Summary)
	}
	// Add chapters
	for _, ch := range manifest.Content.Chapters {
		chapterPath := filepath.Join("output", ch.File)
		chapterFile, err := os.Open(chapterPath)
		if err != nil {
			fmt.Println("failed to open chapter", ch.File, err)
		}
		if err := w.AddChapter(ch, chapterFile); err != nil {
			chapterFile.Close()
			fmt.Println("failed to add chapter", ch.File, err)
		}
		chapterFile.Close()
		fmt.Printf("Added 000: %s\n", ch.File)
	}

	// Add cover if present
	if manifest.Book.Cover != "" {
		coverPath := filepath.Join("output", manifest.Book.Cover)
		if _, err := os.Stat(coverPath); err == nil {
			coverFile, err := os.Open(coverPath)
			if err != nil {
				fmt.Println("failed to open cover: %w", err)
				return
			}
			if err := w.AddAsset(manifest.Book.Cover, coverFile); err != nil {
				coverFile.Close()
				fmt.Println("failed to add cover: %w", err)
				return
			}
			coverFile.Close()
			fmt.Printf("Added 111: %s\n", manifest.Book.Cover)
		}
	}

	// Add any other assets in assets/ directory
	assetsDir := filepath.Join("output", "assets")
	if _, err := os.Stat(assetsDir); err == nil {
		err := filepath.Walk(assetsDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			relPath, err := filepath.Rel("output", path)
			if err != nil {
				return err
			}
			// Skip cover if already added
			if relPath == manifest.Book.Cover {
				return nil
			}
			assetFile, err := os.Open(path)
			if err != nil {
				return fmt.Errorf("failed to open asset %s: %w", relPath, err)
			}
			defer assetFile.Close()
			if err := w.AddAsset(relPath, assetFile); err != nil {
				return fmt.Errorf("failed to add asset %s: %w", relPath, err)
			}
			fmt.Printf("Added 222: %s\n", relPath)
			return nil
		})
		if err != nil {
			fmt.Println("failed to walk assets directory: %w", err)
			return
		}
	}

	// Build the package
	if err := w.Build(context.Background()); err != nil {
		fmt.Println("failed to build package: %w", err)
		return
	}
}

func TestUnpack(t *testing.T) {
	f, err := os.Open("伊索寓言.mdb")
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		t.Fail()
	}

	if err := mdb.CheckCentralDirectorySecurity(f, info.Size()); err != nil {
		t.Fail()
	}

	zr, err := zip.NewReader(f, info.Size())

	zr.RegisterDecompressor(zstd.ZipMethodWinZip, zstd.ZipDecompressor(zstd.WithDecoderMaxWindow(uint64(64<<20))))
	fmt.Printf("zr: %v\n", zr)
}
