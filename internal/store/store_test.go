package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/neikow/nginx-ui-macos/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tempStore(t *testing.T) (*store.Store, func()) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	return s, func() { s.Close() }
}

func TestPutGet(t *testing.T) {
	s, cleanup := tempStore(t)
	defer cleanup()

	type payload struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}

	orig := payload{Name: "alice", Age: 30}
	require.NoError(t, s.Put(store.BucketSettings, "key1", orig))

	var got payload
	require.NoError(t, s.Get(store.BucketSettings, "key1", &got))
	assert.Equal(t, orig, got)
}

func TestGetNotFound(t *testing.T) {
	s, cleanup := tempStore(t)
	defer cleanup()

	var v struct{}
	err := s.Get(store.BucketSettings, "nonexistent", &v)
	assert.ErrorIs(t, err, store.ErrNotFound)
}

func TestDelete(t *testing.T) {
	s, cleanup := tempStore(t)
	defer cleanup()

	require.NoError(t, s.Put(store.BucketSettings, "k", "v"))
	require.NoError(t, s.Delete(store.BucketSettings, "k"))

	var out string
	assert.ErrorIs(t, s.Get(store.BucketSettings, "k", &out), store.ErrNotFound)
}

func TestList(t *testing.T) {
	s, cleanup := tempStore(t)
	defer cleanup()

	type item struct{ Val int }
	require.NoError(t, s.Put(store.BucketHosts, "a", item{1}))
	require.NoError(t, s.Put(store.BucketHosts, "b", item{2}))

	results, err := s.List(store.BucketHosts, func() any { return &item{} })
	require.NoError(t, err)
	assert.Len(t, results, 2)
}

func TestOpenInvalidPath(t *testing.T) {
	_, err := store.Open(filepath.Join(os.DevNull, "bad.db"))
	assert.Error(t, err)
}
