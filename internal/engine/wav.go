package engine

import (
	"encoding/binary"
	"errors"
	"time"
)

// ErrNotWAV is the error for audio that isn't a WAV file, or has no
// format or data chunk.
var ErrNotWAV = errors.New("not a WAV file")

// wavInfo is what the code needs from a WAV file's header.
type wavInfo struct {
	byteRate uint32 // bytes of audio per second
	sizeAt   int    // offset of the data chunk's size field
	dataSize int    // bytes of audio
	// placeholder is true when the data chunk's size is larger than the
	// bytes that follow it. A server that streams WAV writes its header
	// before it knows the size, e.g. ffmpeg's 0xFFFFFFFF.
	placeholder bool
}

// parseWAV reads the header of a RIFF WAV file. It goes through the chunks
// up to "data", skipping the others (e.g. LIST). A placeholder size is
// taken as "the rest of the file".
func parseWAV(b []byte) (wavInfo, error) {
	var info wavInfo
	le := binary.LittleEndian
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return info, ErrNotWAV
	}
	for pos := 12; pos+8 <= len(b); {
		id, size, body := string(b[pos:pos+4]), uint64(le.Uint32(b[pos+4:])), pos+8
		switch id {
		case "fmt ":
			if size < 16 || body+16 > len(b) {
				return info, ErrNotWAV
			}
			info.byteRate = le.Uint32(b[body+8:])
		case "data":
			if info.byteRate == 0 { // no format chunk before the data
				return info, ErrNotWAV
			}
			info.sizeAt = pos + 4
			rest := uint64(len(b) - body)
			if size > rest {
				size, info.placeholder = rest, true
			}
			info.dataSize = int(size)
			return info, nil
		}
		next := uint64(body) + size + size&1 // chunks are padded to an even size
		if next > uint64(len(b)) {
			break
		}
		pos = int(next)
	}
	return info, ErrNotWAV
}

// duration returns the length of the audio.
func (info wavInfo) duration() time.Duration {
	return time.Duration(info.dataSize) * time.Second / time.Duration(info.byteRate)
}

// WAVDuration returns the length of the audio in a WAV file.
func WAVDuration(b []byte) (time.Duration, error) {
	info, err := parseWAV(b)
	if err != nil {
		return 0, err
	}
	return info.duration(), nil
}

// fixSizes writes the real sizes into a header with placeholders, so that
// every player reads the file. b ends with the data chunk, by definition of
// a placeholder.
func fixSizes(b []byte, info wavInfo) {
	if !info.placeholder {
		return
	}
	le := binary.LittleEndian
	le.PutUint32(b[4:], uint32(len(b)-8))
	le.PutUint32(b[info.sizeAt:], uint32(info.dataSize))
}
