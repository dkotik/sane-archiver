package armor

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"io"
)

const (
	blockSize        = 512
	blockBufferSize  = blockSize * 2
	blockHashSize    = crc32.Size
	blockDecodeLimit = blockSize + blockHashSize
)

// Block is a minimal unit of the armored file.
type Block struct {
	Body   [blockSize + MetaTagTotalLength]byte
	Length int
	Index  int
}

// Write appends data up to the block's payload limit.
func (b *Block) Write(data []byte) (n int, err error) {
	if b.Length < 0 || b.Length > blockSize {
		return 0, fmt.Errorf("invalid block length %d", b.Length)
	}
	n = copy(b.Body[b.Length:blockSize], data)
	b.Length += n
	if n < len(data) {
		return n, io.ErrShortWrite
	}
	return n, nil
}

// Seal writes meta tag bytes to the tail. Adds a full checksum to the very end.
func (b *Block) Seal(withMetaTag []byte) {
	clear(b.Body[blockSize:])
	copy(b.Body[blockSize:], withMetaTag)
	checksumStart := blockSize + metaTagPositionChecksum
	copy(b.Body[checksumStart:], ChecksumCompute(b.Body[:checksumStart]))
	// version|sequence|required|redundant|padding|checksum
	// metaTagPositionVersionNumber   = 0
	// metaTagPositionSequenceNumber  = metaTagPositionVersionNumber + blockHashSize
	// metaTagPositionRequiredShards  = metaTagPositionVersionNumber + 1
	// metaTagPositionRedundantShards = metaTagPositionRequiredShards + 1
	// metaTagPositionPaddingLength   = metaTagPositionRedundantShards + 1
	// metaTagPositionChecksum        = metaTagPositionPaddingLength + 2
}

// IsValid returns true if the hash value matches the body.
func (b *Block) IsValid() bool {
	checksumStart := blockSize + metaTagPositionChecksum
	return bytes.Equal(b.Body[checksumStart:], ChecksumCompute(b.Body[:checksumStart]))
}

// IsSibling returns true if two blocks found next to each other belong together.
func (b *Block) IsSibling(a *Block) bool {
	// if the sequence number is lower
	return b.Body[blockSize+metaTagPositionSequenceNumber] >= a.Body[blockSize+metaTagPositionSequenceNumber]
}

// // Bytes returns the proper slice of bytes representing its contents.
// func (b *Block) Bytes() []byte {
// 	return b.Body[:b.Length]
// }

// // IsCrossCheck returns true if the block is small and contains many encodingBoundaryRunes. Boundary blocks are always invalid, because they do not contain a hash
// func (b *Block) IsCrossCheck() bool {
// 	if b.Length < blockHashSize * 3 {
// 		return false
// 	}
// 	return false
// }

func (b *Block) String() string {
	return fmt.Sprintf("Block#%x@%d-%d",
		b.Body[blockSize+metaTagPositionChecksum:blockSize+MetaTagTotalLength],
		b.Index, b.Index+b.Length) // byte range within the file
}
