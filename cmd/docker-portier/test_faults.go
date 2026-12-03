package main

import (
	"fmt"
	"os"
	"strings"
)

// testFaultAfterVolumeRestore is intentionally opt-in and inert in normal
// operation. It gives the integration smoke suite a deterministic failure
// boundary after tar has completed, which is the point where rollback must
// remove or restore every volume touched so far.
func testFaultAfterVolumeRestore(volume string) error {
	selector := strings.TrimSpace(os.Getenv("PORTIER_TEST_FAULT_AFTER_VOLUME_RESTORE"))
	if selector == "" {
		return nil
	}
	for _, candidate := range strings.Split(selector, ",") {
		if strings.TrimSpace(candidate) == volume || strings.TrimSpace(candidate) == "*" {
			return fmt.Errorf("test fault injected after restoring volume %s", volume)
		}
	}
	return nil
}
