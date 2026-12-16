package mdb_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/carmel/mdbook/implementations/go/mdb"
)

func fixturePath(name string) string {
	return filepath.Join("..", "..", "..", "tests", "fixtures", name)
}

func TestSharedFixturesInteroperability(t *testing.T) {
	ctx := context.Background()

	expectedRaw, err := os.ReadFile(fixturePath("valid_book.expected.json"))
	if err != nil {
		t.Fatalf("read expected json: %v", err)
	}
	var expected struct {
		Summary  string            `json:"summary_sha256"`
		Chapters map[string]string `json:"chapters_sha256"`
		Assets   map[string]string `json:"assets_sha256"`
	}
	if err := json.Unmarshal(expectedRaw, &expected); err != nil {
		t.Fatalf("unmarshal expected json: %v", err)
	}

	r, err := mdb.Open(fixturePath("valid_book.mdb"), mdb.WithVerifyChecksums(true))
	if err != nil {
		t.Fatalf("Open valid_book.mdb: %v", err)
	}
	defer func() { _ = r.Close() }()

	sumBytes, err := r.Summary(ctx)
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if sum := sha256.Sum256(sumBytes); hex.EncodeToString(sum[:]) != expected.Summary {
		t.Fatalf("summary hash mismatch")
	}

	for idxStr, wantHash := range expected.Chapters {
		idx, _ := strconv.Atoi(idxStr)
		chBytes, err := r.ChapterByIndex(ctx, idx)
		if err != nil {
			t.Fatalf("ChapterByIndex(%d): %v", idx, err)
		}
		if sum := sha256.Sum256(chBytes); hex.EncodeToString(sum[:]) != wantHash {
			t.Fatalf("chapter index %d hash mismatch", idx)
		}
	}

	for assetPath, wantHash := range expected.Assets {
		assetBytes, err := r.ReadAsset(ctx, assetPath)
		if err != nil {
			t.Fatalf("ReadAsset(%s): %v", assetPath, err)
		}
		if sum := sha256.Sum256(assetBytes); hex.EncodeToString(sum[:]) != wantHash {
			t.Fatalf("asset %s hash mismatch", assetPath)
		}
	}

	if diags := r.Validate(ctx, mdb.ValidationStrict); mdb.HasErrors(diags) {
		t.Fatalf("Validate(strict) diagnostics: %+v", diags)
	}

	rMin, err := mdb.Open(fixturePath("minimal_book.mdb"))
	if err != nil {
		t.Fatalf("Open minimal_book.mdb: %v", err)
	}
	_ = rMin.Close()

	invalidCases := []struct {
		file    string
		wantErr error
	}{
		{"invalid_manifest_json.mdb", mdb.ErrMalformedPackage},
		{"invalid_duplicate_entry.mdb", mdb.ErrMalformedPackage},
		{"invalid_path_traversal.mdb", mdb.ErrPathViolation},
		{"invalid_duplicate_yaml_key.mdb", mdb.ErrInvalidYAML},
		{"invalid_unsupported_version.mdb", mdb.ErrUnsupportedVersion},
	}
	for _, tc := range invalidCases {
		_, err := mdb.Open(fixturePath(tc.file))
		if !errors.Is(err, tc.wantErr) {
			t.Fatalf("Open(%s): got %v, want %v", tc.file, err, tc.wantErr)
		}
	}

	rCorrupt, err := mdb.Open(fixturePath("invalid_corrupt_zstd.mdb"))
	if err != nil {
		t.Fatalf("Open invalid_corrupt_zstd.mdb: %v", err)
	}
	_, sumErr := rCorrupt.Summary(ctx)
	_ = rCorrupt.Close()
	if !errors.Is(sumErr, mdb.ErrMalformedPackage) {
		t.Fatalf("Summary(invalid_corrupt_zstd.mdb): got %v, want ErrMalformedPackage", sumErr)
	}
}
