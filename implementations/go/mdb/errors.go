package mdb

import (
	"errors"
	"fmt"
)

// Error sentinel values for classifying MDB failures via errors.Is.
var (
	ErrMalformedPackage       = errors.New("mdb: malformed package")
	ErrUnsupportedVersion     = errors.New("mdb: unsupported version")
	ErrValidation             = errors.New("mdb: validation failed")
	ErrResourceLimit          = errors.New("mdb: resource limit exceeded")
	ErrUnsupportedCompression = errors.New("mdb: unsupported compression method")
	ErrNotFound               = errors.New("mdb: entry not found")
	ErrChecksumMismatch       = errors.New("mdb: checksum mismatch")
	ErrPathViolation          = errors.New("mdb: invalid package path")
	ErrInvalidYAML            = errors.New("mdb: invalid YAML profile")
	ErrClosed                 = errors.New("mdb: reader is closed")
)

// Error represents a structured MDB error carrying a category sentinel and context.
type Error struct {
	Kind    error
	Path    string
	Message string
	Cause   error
}

func (e *Error) Error() string {
	switch {
	case e.Path != "" && e.Cause != nil:
		return fmt.Sprintf("%s (%s): %s: %v", e.Kind.Error(), e.Path, e.Message, e.Cause)
	case e.Path != "":
		return fmt.Sprintf("%s (%s): %s", e.Kind.Error(), e.Path, e.Message)
	case e.Cause != nil:
		return fmt.Sprintf("%s: %s: %v", e.Kind.Error(), e.Message, e.Cause)
	default:
		return fmt.Sprintf("%s: %s", e.Kind.Error(), e.Message)
	}
}

func (e *Error) Unwrap() []error {
	if e.Cause != nil {
		return []error{e.Kind, e.Cause}
	}
	return []error{e.Kind}
}

func newError(kind error, path, msg string, cause error) error {
	return &Error{
		Kind:    kind,
		Path:    path,
		Message: msg,
		Cause:   cause,
	}
}

// ValidationMode controls how strict Reader.Validate checks optional/compatibility rules.
type ValidationMode int

const (
	// ValidationStandard performs all required MDB 1.0 structural, semantic, and integrity checks.
	ValidationStandard ValidationMode = iota
	// ValidationStrict additionally enforces strict MDB 1.0 recommendations (such as rejecting Deflate
	// and requiring unique chapter titles).
	ValidationStrict
)

// Severity indicates the severity of a validation diagnostic.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Diagnostic describes an issue discovered during Reader.Validate.
type Diagnostic struct {
	Severity Severity
	Code     string
	Path     string
	Message  string
	Err      error
}
