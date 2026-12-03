package xezat

import "errors"

// CygportProcessError is raised when cygport (or bash) exits unsuccessfully.
// Its message is the process' error output.
type CygportProcessError struct{ Msg string }

func (e *CygportProcessError) Error() string { return e.Msg }

// Sentinel errors corresponding to the Ruby exception classes.
var (
	ErrReadmeSyntax                 = errors.New("ReadmeSyntaxError")
	ErrUnregeneratableConfiguration = errors.New("UnregeneratableConfigurationError")
	ErrAutotoolsFileNotFound        = errors.New("AutotoolsFileNotFoundError")
	ErrNoSuchRepository             = errors.New("NoSuchRepositoryError")
	ErrUnoverwritableCygport        = errors.New("UnoverwritableCygportError")
	ErrNoSuchCygclass               = errors.New("NoSuchCygclassError")
	ErrCygclassConflict             = errors.New("CygclassConflictError")
	ErrNoPortDirectory              = errors.New("NoPortDirectoryError")
	ErrNoDistDirectory              = errors.New("NoDistDirectoryError")
	ErrFilePermission               = errors.New("FilePermissionError")
	ErrIllegalState                 = errors.New("IllegalStateError")
	ErrArgument                     = errors.New("ArgumentError")
)
