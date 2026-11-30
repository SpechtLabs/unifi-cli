package credential

import (
	"errors"
	"fmt"
)

// NotFoundError reports that a store holds no secret for an account.
type NotFoundError struct {
	// Account is the account that was looked up.
	Account string
}

// Error implements error.
func (notFound NotFoundError) Error() string {
	return fmt.Sprintf("No credentials are stored for account %q.", notFound.Account)
}

// ReadOnlyError reports that a store cannot be written to.
type ReadOnlyError struct {
	// Store is the name of the read-only store.
	Store string
}

// Error implements error.
func (readOnly ReadOnlyError) Error() string {
	return fmt.Sprintf("The %q credential store is read-only.", readOnly.Store)
}

// UnavailableError reports that a store's backend cannot be reached at all,
// for example because the machine has no keychain or the keychain is locked.
type UnavailableError struct {
	// Store is the name of the unavailable store.
	Store string
}

// Error implements error.
func (unavailable UnavailableError) Error() string {
	return fmt.Sprintf("The %q credential store is not available.", unavailable.Store)
}

// IsNotFound reports whether err was caused by a NotFoundError.
func IsNotFound(err error) bool {
	var notFound NotFoundError

	return errors.As(err, &notFound)
}

// IsReadOnly reports whether err was caused by a ReadOnlyError.
func IsReadOnly(err error) bool {
	var readOnly ReadOnlyError

	return errors.As(err, &readOnly)
}

// IsUnavailable reports whether err was caused by an UnavailableError.
func IsUnavailable(err error) bool {
	var unavailable UnavailableError

	return errors.As(err, &unavailable)
}
