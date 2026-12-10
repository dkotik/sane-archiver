package armor

import (
	"encoding/binary"
	"hash"
	"hash/crc32"
	"io"
)

const (
	// ShardLimit is constrained by the Reed-Solomon implementation limit.
	ShardLimit = 256
)

type ShardEncoder struct {
	w   io.Writer
	c   hash.Hash32
	tag [shardTagSize]byte
}

func NewShardEncoder(w io.Writer, checkSum hash.Hash32, prefill *ShardTag) (s *ShardEncoder) {
	if checkSum == nil {
		checkSum = crc32.New(tablePolynomial)
	}
	s = &ShardEncoder{
		w: w,
		c: checkSum,
	}

	tag := ShardTag{}
	if prefill != nil {
		tag = *prefill
	}
	if tag.Version == 0 {
		tag.Version = Version
	}
	_, _ = tag.Write(s.tag[:])
	return
}

func (s *ShardEncoder) Write(b []byte) (n int, err error) {
	n, err = s.w.Write(b)
	if n < 0 || n > len(b) {
		return 0, io.ErrShortWrite
	}
	if n > 0 {
		hashed, hashErr := s.c.Write(b[:n])
		if hashErr != nil {
			return n, hashErr
		}
		if hashed != n {
			return n, io.ErrShortWrite
		}
	}
	if err == nil && n < len(b) {
		err = io.ErrShortWrite
	}
	return n, err
}

// Seal writes the tag followed by a checksum of the shard payload.
func (s *ShardEncoder) Seal() error {
	if _, err := writeFull(s.w, s.tag[:]); err != nil {
		return err
	}

	var checkSumBytes [4]byte
	binary.BigEndian.PutUint32(checkSumBytes[:], s.c.Sum32())
	if _, err := writeFull(s.w, checkSumBytes[:]); err != nil {
		return err
	}
	s.c.Reset()
	return nil
}

// SetBlockSequence updates the tag with a new block sequence and checksum.
func (s *ShardEncoder) SetBlockSequence(n uint64) {
	binary.BigEndian.PutUint64(
		s.tag[shardTagBlockSequencePosition:shardTagShardSequencePosition], n)
	s.refreshTagChecksum()
}

// SetShardSequence updates the tag with a new shard sequence and checksum.
func (s *ShardEncoder) SetShardSequence(n uint8) {
	binary.BigEndian.PutUint16(s.tag[shardTagShardSequencePosition:shardTagChecksumPosition], uint16(n))
	s.refreshTagChecksum()
}

func (s *ShardEncoder) refreshTagChecksum() {
	copy(s.tag[shardTagChecksumPosition:], Hash(s.tag[:shardTagChecksumPosition]))
}
