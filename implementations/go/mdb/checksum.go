package mdb

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

const checksumFileName = "checksums.sha256"

// ChecksumEntry represents one line of checksums.sha256.
type ChecksumEntry struct {
	Digest string
	Path   string
}

// ParseChecksums parses checksums.sha256 content in standard "<64-hex>  <path>" format.
func ParseChecksums(data []byte) ([]ChecksumEntry, error) {
	lines := strings.Split(string(data), "\n")
	var entries []ChecksumEntry
	seen := make(map[string]struct{})

	for idx, rawLine := range lines {
		line := strings.TrimSuffix(rawLine, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line) < 67 || line[64] != ' ' || (line[65] != ' ' && line[65] != '*') {
			return nil, newError(ErrChecksumMismatch, checksumFileName, fmt.Sprintf("malformed checksum line %d", idx+1), nil)
		}
		digest := strings.ToLower(line[:64])
		if _, err := hex.DecodeString(digest); err != nil {
			return nil, newError(ErrChecksumMismatch, checksumFileName, fmt.Sprintf("invalid hex digest on line %d", idx+1), err)
		}
		p := line[66:]
		if err := ValidatePackagePath(p); err != nil {
			return nil, err
		}
		if p == checksumFileName {
			// Spec Section 6: checksums.sha256 excludes itself.
			continue
		}
		if _, dup := seen[p]; dup {
			return nil, newError(ErrChecksumMismatch, checksumFileName, fmt.Sprintf("duplicate checksum entry for %q", p), nil)
		}
		seen[p] = struct{}{}
		entries = append(entries, ChecksumEntry{Digest: digest, Path: p})
	}
	return entries, nil
}

// FormatChecksums formats SHA-256 digests deterministically sorted by package path.
func FormatChecksums(files map[string][]byte) []byte {
	paths := make([]string, 0, len(files))
	for p := range files {
		if p == checksumFileName {
			continue
		}
		paths = append(paths, p)
	}
	sort.Strings(paths)

	var b strings.Builder
	for _, p := range paths {
		sum := sha256.Sum256(files[p])
		b.WriteString(hex.EncodeToString(sum[:]))
		b.WriteString("  ")
		b.WriteString(p)
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
