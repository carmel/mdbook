package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/carmel/mdbook/implementations/go/mdb"
)

const usage = `MDB - Markdown Book Format CLI

Usage:
  mdb info <file.mdb>              		Show book metadata
  mdb validate <file.mdb>          		Validate MDB package
  mdb unpack <file.mdb> [outdir]   		Extract MDB package to directory
  mdb pack <indir> [file.mdb]      		Create MDB package from directory
  mdb unpack_epub <file.epub> [outdir]	Extract EPUB package to directory
  mdb toc <file.mdb>               		Show table of contents

Options:
  -h, --help    Show this help message
  -v, --version Show version information
`

const version = "mdb-go 1.0.0"

func main() {
	if len(os.Args) < 2 {
		// fmt.Fprintln(os.Stderr, usage)
		os.Exit(1)
	}

	cmd := os.Args[1]
	switch cmd {
	case "info":
		if err := cmdInfo(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "validate":
		if err := cmdValidate(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "unpack":
		if err := cmdUnpack(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "pack":
		if err := cmdPack(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "toc":
		if err := cmdToc(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "unpack_epub":
		if err := mdb.UnpackEpub(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "-h", "--help", "help":
		fmt.Print(usage)
		os.Exit(0)
	case "-v", "--version", "version":
		fmt.Println(version)
		os.Exit(0)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n%s", cmd, usage)
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	os.Exit(1)
}

// cmdInfo displays book metadata in human-readable format
func cmdInfo(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: mdb info <file.mdb>")
	}

	r, err := mdb.Open(args[0])
	if err != nil {
		return err
	}
	defer r.Close()

	m := r.Manifest()

	fmt.Println("=== MDB Book Information ===")
	fmt.Println()
	fmt.Printf("Format:      %s\n", m.Format)
	fmt.Printf("Version:     %s\n", m.Version)
	fmt.Println()
	fmt.Println("--- Book Metadata ---")
	fmt.Printf("ID:          %s\n", m.Book.ID)
	fmt.Printf("Title:       %s\n", m.Book.Title)
	if m.Book.Subtitle != "" {
		fmt.Printf("Subtitle:    %s\n", m.Book.Subtitle)
	}
	if len(m.Book.Author) > 0 {
		fmt.Printf("Author(s):   %v\n", m.Book.Author)
	}
	if len(m.Book.Translator) > 0 {
		fmt.Printf("Translator:  %v\n", m.Book.Translator)
	}
	if len(m.Book.Editor) > 0 {
		fmt.Printf("Editor:      %v\n", m.Book.Editor)
	}
	fmt.Printf("Language:    %s\n", m.Book.Language)
	if m.Book.Publisher != "" {
		fmt.Printf("Publisher:   %s\n", m.Book.Publisher)
	}
	if len(m.Book.Category) > 0 {
		fmt.Printf("Categories:  %v\n", m.Book.Category)
	}
	if len(m.Book.Tags) > 0 {
		fmt.Printf("Tags:        %v\n", m.Book.Tags)
	}
	if m.Book.Description != "" {
		fmt.Printf("Description: %s\n", m.Book.Description)
	}
	if m.Book.PublishedAt != "" {
		fmt.Printf("Published:   %s\n", m.Book.PublishedAt)
	}
	if m.Book.UpdatedAt != "" {
		fmt.Printf("Updated:     %s\n", m.Book.UpdatedAt)
	}
	if m.Book.License != "" {
		fmt.Printf("License:     %s\n", m.Book.License)
	}
	if m.Book.Rights != "" {
		fmt.Printf("Rights:      %s\n", m.Book.Rights)
	}
	if m.Book.Cover != "" {
		fmt.Printf("Cover:       %s\n", m.Book.Cover)
	}
	if m.Book.Summary != "" {
		fmt.Printf("Summary:     %s\n", m.Book.Summary)
	}
	fmt.Println()
	fmt.Println("--- Content ---")
	fmt.Printf("Encoding:    %s\n", m.Content.Encoding)
	fmt.Printf("Markdown:    %s\n", m.Content.Markdown)
	fmt.Printf("Chapters:    %d\n", len(m.Content.Chapters))

	return nil
}

// cmdValidate validates an MDB package and reports any errors
func cmdValidate(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: mdb validate <file.mdb>")
	}

	filePath := args[0]
	fmt.Printf("Validating: %s\n", filePath)

	r, err := mdb.Open(filePath)
	if err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}
	defer r.Close()

	ctx := context.Background()

	// Validate manifest is already done during Open
	fmt.Println("✓ Manifest structure valid")

	// Verify all chapters exist and are valid UTF-8
	manifest := r.Manifest()
	for idx, ch := range manifest.Content.Chapters {
		content, err := r.Chapter(ctx, idx+1)
		if err != nil {
			return fmt.Errorf("chapter %d (%s) validation failed: %w", idx+1, ch.Title, err)
		}
		if len(content) == 0 {
			return fmt.Errorf("chapter %d (%s) is empty", idx+1, ch.Title)
		}
	}
	fmt.Printf("✓ All %d chapters valid\n", len(manifest.Content.Chapters))

	// Verify cover if present
	if manifest.Book.Cover != "" {
		assetData, err := r.ReadAsset(ctx, manifest.Book.Cover)
		if err != nil {
			return fmt.Errorf("cover asset validation failed: %w", err)
		}
		fmt.Printf("✓ Cover asset valid (%d bytes)\n", len(assetData))
	}

	fmt.Println()
	fmt.Println("✓ Validation passed")
	return nil
}

// cmdUnpack extracts an MDB package to a directory
func cmdUnpack(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: mdb unpack <file.mdb> [outdir]")
	}

	mdbPath := args[0]
	outDir := ""
	if len(args) > 1 {
		outDir = args[1]
	}

	if outDir == "" {
		outDir = strings.TrimSuffix(filepath.Base(mdbPath), filepath.Ext(mdbPath))
	}

	r, err := mdb.Open(mdbPath)
	if err != nil {
		return err
	}
	defer r.Close()

	ctx := context.Background()

	// Create output directory
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	manifest := r.Manifest()

	// Write manifest.yaml (MDB canonical format)
	manifestYAML, err := mdb.EncodeManifest(manifest)
	if err != nil {
		return fmt.Errorf("failed to encode manifest: %w", err)
	}
	manifestPath := filepath.Join(outDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, manifestYAML, 0644); err != nil {
		return fmt.Errorf("failed to write manifest: %w", err)
	}
	fmt.Printf("Extracted: manifest.yaml\n")

	// Extract summary
	summary := r.Summary(ctx)
	if summary != nil {
		summaryPath := filepath.Join(outDir, manifest.Book.Summary)
		if err := os.WriteFile(summaryPath, summary, 0644); err != nil {
			return fmt.Errorf("failed to write summary: %w", err)
		}
		fmt.Printf("Extracted: %s\n", manifest.Book.Summary)
	}

	// Extract chapters
	chaptersDir := filepath.Join(outDir, "chapters")
	if err := os.MkdirAll(chaptersDir, 0755); err != nil {
		return fmt.Errorf("failed to create chapters directory: %w", err)
	}

	for idx, ch := range manifest.Content.Chapters {
		content, err := r.Chapter(ctx, idx+1)
		if err != nil {
			return fmt.Errorf("failed to read chapter %d: %w", idx+1, err)
		}
		chapterPath := filepath.Join(outDir, ch.File)
		chapterDir := filepath.Dir(chapterPath)
		if err := os.MkdirAll(chapterDir, 0755); err != nil {
			return fmt.Errorf("failed to create chapter directory: %w", err)
		}
		if err := os.WriteFile(chapterPath, content, 0644); err != nil {
			return fmt.Errorf("failed to write chapter %s: %w", ch.File, err)
		}
		fmt.Printf("Extracted: %s\n", ch.File)
	}

	// Extract cover if present
	if manifest.Book.Cover != "" {
		coverData, err := r.ReadAsset(ctx, manifest.Book.Cover)
		if err != nil {
			return fmt.Errorf("failed to read cover: %w", err)
		}
		coverPath := filepath.Join(outDir, manifest.Book.Cover)
		coverDir := filepath.Dir(coverPath)
		if err := os.MkdirAll(coverDir, 0755); err != nil {
			return fmt.Errorf("failed to create cover directory: %w", err)
		}
		if err := os.WriteFile(coverPath, coverData, 0644); err != nil {
			return fmt.Errorf("failed to write cover: %w", err)
		}
		fmt.Printf("Extracted: %s\n", manifest.Book.Cover)
	}

	// Extract any other assets in assets/ directory
	entries := r.Entries()
	for _, entryPath := range entries {
		if entryPath != manifest.Book.Cover &&
			entryPath != manifest.Book.Summary &&
			!isChapterFile(manifest, entryPath) &&
			entryPath != "manifest.yaml" &&
			entryPath != "checksums.sha256" {
			assetData, err := r.ReadAsset(ctx, entryPath)
			if err != nil {
				return fmt.Errorf("failed to read asset %s: %w", entryPath, err)
			}
			assetPath := filepath.Join(outDir, entryPath)
			assetDir := filepath.Dir(assetPath)
			if err := os.MkdirAll(assetDir, 0755); err != nil {
				return fmt.Errorf("failed to create asset directory: %w", err)
			}
			if err := os.WriteFile(assetPath, assetData, 0644); err != nil {
				return fmt.Errorf("failed to write asset %s: %w", entryPath, err)
			}
			fmt.Printf("Extracted: %s\n", entryPath)
		}
	}

	fmt.Printf("\nExtraction complete: %s\n", outDir)
	return nil
}

func isChapterFile(manifest mdb.Manifest, path string) bool {
	for _, ch := range manifest.Content.Chapters {
		if ch.File == path {
			return true
		}
	}
	return false
}

// cmdPack creates an MDB package from a directory
func cmdPack(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: mdb pack <indir> [file.mdb]")
	}
	inDir := args[0]
	mdbPath := ""
	if len(args) > 1 {
		mdbPath = args[1]
	}

	if mdbPath == "" {
		mdbPath = inDir + ".mdb"
	}

	// Read manifest.yaml (or .yml)
	var manifest mdb.Manifest
	var manifestData []byte
	var err error

	manifestPath := filepath.Join(inDir, "manifest.yaml")
	manifestData, err = os.ReadFile(manifestPath)
	if err != nil {
		manifestPath = filepath.Join(inDir, "manifest.yml")
		manifestData, err = os.ReadFile(manifestPath)
		if err != nil {
			return fmt.Errorf("manifest not found: need manifest.yaml or manifest.yml in %s", inDir)
		}
		fmt.Println("Using manifest.yml")
	} else {
		fmt.Println("Using manifest.yaml")
	}

	// Parse YAML manifest
	manifest, err = mdb.ParseAndValidateManifest(manifestData, mdb.Limits{})
	if err != nil {
		return fmt.Errorf("failed to parse manifest: %w", err)
	}

	// Create output file
	outFile, err := os.Create(mdbPath)
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	defer outFile.Close()

	// Create writer
	w := mdb.NewWriter(outFile, mdb.WithChecksums(true))
	if err := w.SetManifest(manifest); err != nil {
		return fmt.Errorf("failed to set manifest: %w", err)
	}

	// Add summary
	if manifest.Book.Summary != "" {
		summaryPath := filepath.Join(inDir, manifest.Book.Summary)
		summaryFile, err := os.Open(summaryPath)
		if err != nil {
			return fmt.Errorf("failed to open summary: %w", err)
		}
		if err := w.SetSummary(summaryFile); err != nil {
			summaryFile.Close()
			return fmt.Errorf("failed to add summary: %w", err)
		}
		summaryFile.Close()
		fmt.Printf("Added: %s\n", manifest.Book.Summary)
	}
	// Add chapters
	for _, ch := range manifest.Content.Chapters {
		chapterPath := filepath.Join(inDir, ch.File)
		chapterFile, err := os.Open(chapterPath)
		if err != nil {
			return fmt.Errorf("failed to open chapter %s: %w", ch.File, err)
		}
		if err := w.AddChapter(ch, chapterFile); err != nil {
			chapterFile.Close()
			return fmt.Errorf("failed to add chapter %s: %w", ch.File, err)
		}
		chapterFile.Close()
		fmt.Printf("Added: %s\n", ch.File)
	}

	// Add cover if present
	if manifest.Book.Cover != "" {
		coverPath := filepath.Join(inDir, manifest.Book.Cover)
		if _, err := os.Stat(coverPath); err == nil {
			coverFile, err := os.Open(coverPath)
			if err != nil {
				return fmt.Errorf("failed to open cover: %w", err)
			}
			if err := w.AddAsset(manifest.Book.Cover, coverFile); err != nil {
				coverFile.Close()
				return fmt.Errorf("failed to add cover: %w", err)
			}
			coverFile.Close()
			fmt.Printf("Added: %s\n", manifest.Book.Cover)
		}
	}

	// Add any other assets in assets/ directory
	assetsDir := filepath.Join(inDir, "assets")
	if _, err := os.Stat(assetsDir); err == nil {
		err := filepath.Walk(assetsDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			relPath, err := filepath.Rel(inDir, path)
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
			fmt.Printf("Added: %s\n", relPath)
			return nil
		})
		if err != nil {
			return err
		}
	}

	// Build the package
	if err := w.Build(context.Background()); err != nil {
		return fmt.Errorf("failed to build package: %w", err)
	}

	fmt.Printf("\nPackage created: %s\n", mdbPath)
	return nil
}

// cmdToc displays the table of contents
func cmdToc(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: mdb toc <file.mdb>")
	}

	r, err := mdb.Open(args[0])
	if err != nil {
		return err
	}
	defer r.Close()

	manifest := r.Manifest()

	fmt.Printf("Table of Contents: %s\n", manifest.Book.Title)
	if manifest.Book.Subtitle != "" {
		fmt.Printf("%s\n", manifest.Book.Subtitle)
	}
	fmt.Println()

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "Index\tTitle\tFile")
	fmt.Fprintln(w, "-----\t-----\t----")
	for idx, ch := range manifest.Content.Chapters {
		fmt.Fprintf(w, "%d\t%s\t%s\n", idx+1, ch.Title, ch.File)
	}
	w.Flush()

	fmt.Printf("\nTotal chapters: %d\n", len(manifest.Content.Chapters))
	return nil
}
