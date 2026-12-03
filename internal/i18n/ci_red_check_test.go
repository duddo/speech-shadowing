package i18n

import "testing"

// Deliberately failing test: checks that CI marks the PR red (T04 AC).
// Never merged.
func TestCIRedCheck(t *testing.T) {
	t.Fatal("deliberate failure")
}
