package armor

import (
	"errors"
	"io"
)

// SliceType provides a hint as to how the Slice should be processed.
type SliceType uint8

const (
	// SliceSizeLimit determines when the slice constructor stops retaining data. It is calculated by adding Shard size, one byte for the number of required shards, one byte for the number of redundancy shards, two bytes for the padding length (by which the recovered data is truncated), and the Hash size.
	SliceSizeLimit = blockSize + ReedSolomonMetaBinaryLength + blockHashSize
)

// Slice can contain either a shard, a shard family boundary, or a tail marker.
type Slice struct {
	Body   [SliceSizeLimit]byte // contents buffer
	Index  int                  // the cursor position where the slice began
	Length int                  // contents length
}

// Write appends data to the slice. A short write marks the slice invalid by
// advancing Length past the available buffer, so callers can detect overflow.
func (s *Slice) Write(data []byte) (int, error) {
	if s.Length < 0 || s.Length > len(s.Body) {
		return 0, errors.New("invalid slice length")
	}
	n := copy(s.Body[s.Length:], data)
	s.Length += len(data)
	if n != len(data) {
		return n, io.ErrShortWrite
	}
	return n, nil
}

// WriteChecksum adds a checksum to the body. If there is not enough space in the buffer, the Slice will overrun in length and will be marked as invalid.
func (s *Slice) WriteChecksum() {
	if s.Length < 0 || s.Length > len(s.Body) {
		return
	}
	_, _ = s.Write(Hash(s.Body[:s.Length]))
}
