// Package mocks holds an in-memory config.Store for tests.
package mocks

import (
	"context"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/config"
)

// Store is an in-memory config.Store that records its calls.
type Store struct {
	mu sync.Mutex

	// File is the stored configuration.
	File config.File

	// LoadError makes Load fail when set.
	LoadError humane.Error

	// SaveError makes Save fail when set.
	SaveError humane.Error

	// Saves records every file passed to Save.
	Saves []config.File
}

var _ config.Store = (*Store)(nil)

// NewStore returns a store holding the given configuration.
func NewStore(file config.File) *Store {
	return &Store{File: file.WithDefaults()}
}

// Load returns the stored configuration.
func (store *Store) Load(context.Context) (config.File, humane.Error) {
	store.mu.Lock()
	defer store.mu.Unlock()

	if store.LoadError != nil {
		return config.File{}, store.LoadError
	}

	return store.File, nil
}

// Save replaces the stored configuration.
func (store *Store) Save(_ context.Context, file config.File) humane.Error {
	store.mu.Lock()
	defer store.mu.Unlock()

	if store.SaveError != nil {
		return store.SaveError
	}

	store.File = file
	store.Saves = append(store.Saves, file)

	return nil
}

// Location returns a fixed marker.
func (store *Store) Location() string {
	return "memory"
}
