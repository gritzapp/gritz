package testx

import (
	"os"
	"syscall"
	"testing"

	"gotest.tools/v3/assert"
)

// WriteFile is os.WriteFile for tests: it fails the test on error, and holds
// syscall.ForkLock for reading while the file is open for writing.
//
// Without the lock, a parallel test can fork between the open and the close.
// The child inherits the write fd until it execs, and exec of the written
// file fails with ETXTBSY ("text file busy") while any process holds it open
// for writing. Use WriteFile for any file a test later executes. See
// https://go.dev/issue/22315.
func WriteFile(t testing.TB, name string, data []byte, perm os.FileMode) {
	t.Helper()
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	assert.NilError(t, os.WriteFile(name, data, perm))
}
