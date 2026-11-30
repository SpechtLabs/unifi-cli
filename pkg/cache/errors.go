package cache

import (
	"errors"
	"fmt"
)

// SecretError reports that a value was refused because it carries a field
// that looks like a secret.
type SecretError struct {
	// Field is the path of the offending field, as in "wifi.x_passphrase".
	Field string
}

// Error implements error.
func (secretErr SecretError) Error() string {
	return fmt.Sprintf("The value has a field %q that looks like a secret.", secretErr.Field)
}

// IsSecret reports whether err was caused by a SecretError.
func IsSecret(err error) bool {
	_, isSecret := errors.AsType[SecretError](err)

	return isSecret
}

// NamespaceError reports a namespace that cannot name a directory.
type NamespaceError struct {
	// Namespace is the rejected namespace.
	Namespace string
}

// Error implements error.
func (namespaceErr NamespaceError) Error() string {
	return fmt.Sprintf("%q is not a cache namespace.", namespaceErr.Namespace)
}
