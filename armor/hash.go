package armor

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
)

// Official documentation says that Koopman is superior for error detection.
var tablePolynomial = crc32.MakeTable(crc32.Koopman)

// Hash returns a checksum for error correction.
func Hash(in []byte) []byte {
	var checksum [crc32.Size]byte
	binary.BigEndian.PutUint32(checksum[:], crc32.Checksum(in, tablePolynomial))
	return checksum[:]
}

// ChecksumCompute returns a checksum for error correction.
func ChecksumCompute(in []byte) []byte {
	return Hash(in)
}

func ChecksumValidate(b []byte) bool {
	// TODO: make sure this function does not cause race conditions due to using the table?
	length := len(b)
	if length < blockHashSize {
		return false
	}
	length -= blockHashSize
	return bytes.Equal(b[length:], Hash(b[:length]))
}
