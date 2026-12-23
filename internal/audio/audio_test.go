package audio

import (
	"fmt"
	"strings"
	"testing"
)

// TestTail checks that run keeps the end of a long log, in bounded memory.
func TestTail(t *testing.T) {
	log := &tail{max: 10}
	var all strings.Builder
	for i := range 100 {
		line := fmt.Sprintf("line %d\n", i)
		log.Write([]byte(line))
		all.WriteString(line)
		if len(log.buf) > 2*log.max+len(line) {
			t.Fatalf("after %d lines, %d bytes kept", i+1, len(log.buf))
		}
	}
	if got, want := log.String(), all.String()[all.Len()-10:]; got != want {
		t.Errorf("tail %q, want %q", got, want)
	}
}
