package testx

import (
	"os"
	"syscall"
	"testing"

	"gotest.tools/v3/assert"
)

// WriteExecutable writes data to the named file with mode 0o755, failing the
// test on error. It holds syscall.ForkLock for reading while the file is open
// for writing.
//
// Without the lock, a parallel test can fork between the open and the close.
// The child inherits the write fd until it execs, and exec of the written
// file fails with ETXTBSY ("text file busy") while any process holds it open
// for writing. See https://go.dev/issue/22315.
func WriteExecutable(t testing.TB, name string, data []byte) {
	t.Helper()
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	assert.NilError(t, os.WriteFile(name, data, 0o755))
}
