//go:build confine_proof && (!linux || !amd64)

package confine

import (
	"runtime"
	"testing"
)

func TestLinuxConfinementProof(t *testing.T) {
	t.Fatal(proofSupport(runtime.GOOS, runtime.GOARCH, ABI()))
}
