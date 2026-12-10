package syncx

import (
	"testing"

	"gotest.tools/v3/assert"
)

func TestMap(t *testing.T) {
	// Arrange
	var m Map[int64, string]

	// Act
	_, missing := m.Load(1)
	stored, storedLoaded := m.LoadOrStore(1, "a")
	kept, keptLoaded := m.LoadOrStore(1, "b")
	got, ok := m.Load(1)
	m.Delete(1)
	_, deleted := m.Load(1)

	// Assert
	assert.Equal(t, missing, false)
	assert.Equal(t, stored, "a")
	assert.Equal(t, storedLoaded, false)
	assert.Equal(t, kept, "a")
	assert.Equal(t, keptLoaded, true)
	assert.Equal(t, got, "a")
	assert.Equal(t, ok, true)
	assert.Equal(t, deleted, false)
}
