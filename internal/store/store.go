// Package store provides a bbolt-based persistent key-value store with
// typed bucket helpers used across the application.
package store

import (
	"encoding/json"
	"fmt"
	"time"

	bolt "go.etcd.io/bbolt"
)

// Bucket names used throughout the application.
const (
	BucketUsers    = "users"
	BucketHosts    = "hosts"
	BucketACL      = "acl"
	BucketCerts    = "certs"
	BucketSettings = "settings"
	BucketSessions = "sessions"
)

// Store wraps a bbolt database and provides typed access methods.
type Store struct {
	db *bolt.DB
}

// Open opens (or creates) the bbolt database at the given path.
func Open(path string) (*Store, error) {
	db, err := bolt.Open(path, 0600, &bolt.Options{Timeout: 2 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}

	// Ensure all buckets exist.
	buckets := []string{
		BucketUsers, BucketHosts, BucketACL,
		BucketCerts, BucketSettings, BucketSessions,
	}
	err = db.Update(func(tx *bolt.Tx) error {
		for _, b := range buckets {
			if _, err := tx.CreateBucketIfNotExists([]byte(b)); err != nil {
				return fmt.Errorf("create bucket %q: %w", b, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("init buckets: %w", err)
	}

	return &Store{db: db}, nil
}

// Close closes the underlying database.
func (s *Store) Close() error {
	return s.db.Close()
}

// DB returns the underlying bbolt.DB for advanced operations.
func (s *Store) DB() *bolt.DB {
	return s.db
}

// Put serialises v as JSON and stores it under key in bucket.
func (s *Store) Put(bucket, key string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte(bucket)).Put([]byte(key), data)
	})
}

// Get retrieves the value for key from bucket and deserialises it into v.
// Returns ErrNotFound if the key does not exist.
func (s *Store) Get(bucket, key string, v any) error {
	return s.db.View(func(tx *bolt.Tx) error {
		data := tx.Bucket([]byte(bucket)).Get([]byte(key))
		if data == nil {
			return ErrNotFound
		}
		return json.Unmarshal(data, v)
	})
}

// Delete removes key from bucket.
func (s *Store) Delete(bucket, key string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte(bucket)).Delete([]byte(key))
	})
}

// List returns all values in bucket deserialised into a slice via the
// provided factory function.
func (s *Store) List(bucket string, factory func() any) ([]any, error) {
	var results []any
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte(bucket)).ForEach(func(k, v []byte) error {
			item := factory()
			if err := json.Unmarshal(v, item); err != nil {
				return fmt.Errorf("unmarshal key %q: %w", k, err)
			}
			results = append(results, item)
			return nil
		})
	})
	return results, err
}

// ErrNotFound is returned when a key does not exist in the store.
var ErrNotFound = fmt.Errorf("not found")
