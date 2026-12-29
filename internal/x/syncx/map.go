// Package syncx holds typed wrappers for the sync package.
package syncx

import "sync"

// Map is a sync.Map whose keys are K and values V. The zero Map is empty
// and ready for use; a Map must not be copied after first use.
type Map[K comparable, V any] struct {
	m sync.Map
}

// Load returns the value stored for key, and whether one was.
func (m *Map[K, V]) Load(key K) (V, bool) {
	v, ok := m.m.Load(key)
	if !ok {
		var zero V
		return zero, false
	}
	return v.(V), true
}

// LoadOrStore returns the value stored for key if there is one, and stores
// and returns value otherwise. loaded reports whether the value was loaded.
func (m *Map[K, V]) LoadOrStore(key K, value V) (actual V, loaded bool) {
	v, loaded := m.m.LoadOrStore(key, value)
	return v.(V), loaded
}

// Delete deletes the value for key.
func (m *Map[K, V]) Delete(key K) {
	m.m.Delete(key)
}
