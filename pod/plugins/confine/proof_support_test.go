package confine

import (
	"fmt"
	"testing"
)

func proofSupport(goos, goarch string, abi int) error {
	if goos != "linux" || goarch != "amd64" || abi < 6 {
		return fmt.Errorf("proof requires Linux amd64 and Landlock ABI >= 6 (got %s/%s, ABI %d)", goos, goarch, abi)
	}
	return nil
}

func TestProofSupport(t *testing.T) {
	for _, platform := range []struct {
		os, arch  string
		abi       int
		supported bool
	}{
		{"darwin", "amd64", 0, false},
		{"linux", "arm64", 6, false},
		{"linux", "amd64", 0, false},
		{"linux", "amd64", 5, false},
		{"linux", "amd64", 6, true},
	} {
		if err := proofSupport(platform.os, platform.arch, platform.abi); (err == nil) != platform.supported {
			t.Errorf("%+v: %v", platform, err)
		}
	}
}
