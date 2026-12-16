package mdb

import (
	"path"
	"regexp"
	"strings"

	"github.com/carmel/mdbook/implementations/go/mdb/internal/zipguard"
)

var chapterPathPattern = regexp.MustCompile(`^chapters/[^/]+\.md$`)

var precompressedExtensions = map[string]struct{}{
	".jpg":   {},
	".jpeg":  {},
	".png":   {},
	".webp":  {},
	".gif":   {},
	".avif":  {},
	".heic":  {},
	".mp3":   {},
	".aac":   {},
	".ogg":   {},
	".opus":  {},
	".flac":  {},
	".mp4":   {},
	".m4a":   {},
	".webm":  {},
	".woff":  {},
	".woff2": {},
	".zip":   {},
	".gz":    {},
	".zst":   {},
}

// ValidatePackagePath validates a package-relative POSIX file path using OS-independent rules.
func ValidatePackagePath(p string) error {
	if err := zipguard.ValidateEntryName(p, false); err != nil {
		return newError(ErrPathViolation, p, err.Error(), err)
	}
	return nil
}

// ValidateChapterPath validates that p is a valid flat chapter path matching ^chapters/[^/]+\.md$.
func ValidateChapterPath(p string) error {
	if err := ValidatePackagePath(p); err != nil {
		return err
	}
	if !chapterPathPattern.MatchString(p) {
		return newError(ErrPathViolation, p, "chapter file must match ^chapters/[^/]+\\.md$", nil)
	}
	return nil
}

// ValidateAssetPath validates a package-relative resource path (must be a valid POSIX path and
// must not collide with reserved root control files).
func ValidateAssetPath(p string) error {
	if err := ValidatePackagePath(p); err != nil {
		return err
	}
	switch p {
	case "manifest.yaml", "manifest.yml", "summary.md", "checksums.sha256":
		return newError(ErrPathViolation, p, "asset path conflicts with reserved package file", nil)
	}
	return nil
}

func isPrecompressedAsset(p string) bool {
	ext := strings.ToLower(path.Ext(p))
	_, ok := precompressedExtensions[ext]
	return ok
}
