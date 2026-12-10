package armor

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"strings"
	"testing"
)

func TestChecksumValidate(t *testing.T) {
	payload := []byte("checksum payload")
	valid := append(append([]byte(nil), payload...), Hash(payload)...)
	invalid := append([]byte(nil), valid...)
	invalid[len(invalid)-1] ^= 0xff

	tests := []struct {
		name string
		data []byte
		want bool
	}{
		{name: "valid checksum", data: valid, want: true},
		{name: "modified checksum", data: invalid, want: false},
		{name: "too short", data: []byte{1, 2, 3}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ChecksumValidate(tt.data); got != tt.want {
				t.Fatalf("ChecksumValidate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBlockWriteAndSeal(t *testing.T) {
	tests := []struct {
		name    string
		data    []byte
		wantN   int
		wantErr error
	}{
		{name: "payload fits", data: []byte("payload"), wantN: len("payload")},
		{name: "payload is truncated at block limit", data: make([]byte, blockSize+1), wantN: blockSize, wantErr: io.ErrShortWrite},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var block Block
			n, err := block.Write(tt.data)
			if n != tt.wantN {
				t.Fatalf("Write() count = %d, want %d", n, tt.wantN)
			}
			if tt.wantErr == nil && err != nil {
				t.Fatalf("Write() error = %v, want nil", err)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("Write() error = %v, want %v", err, tt.wantErr)
			}
			block.Seal(make([]byte, MetaTagTotalLength))
			if !block.IsValid() {
				t.Fatal("sealed block should be valid")
			}
			block.Body[0] ^= 0xff
			if block.IsValid() {
				t.Fatal("modified block should be invalid")
			}
		})
	}

	t.Run("invalid starting length", func(t *testing.T) {
		block := Block{Length: blockSize + 1}
		if _, err := block.Write([]byte{1}); err == nil {
			t.Fatal("Write() should reject an invalid block length")
		}
	})
}

func TestSliceWriteChecksumAndBounds(t *testing.T) {
	tests := []struct {
		name         string
		length       int
		data         []byte
		wantN        int
		wantErr      error
		wantErrText  string
		wantChecksum bool
		wantOverflow bool
	}{
		{name: "checksum fits", data: []byte("slice payload"), wantN: len("slice payload"), wantChecksum: true},
		{name: "write overflows", data: make([]byte, SliceSizeLimit+1), wantN: SliceSizeLimit, wantErr: io.ErrShortWrite, wantOverflow: true},
		{name: "invalid starting length", length: -1, data: []byte("x"), wantErrText: "invalid slice length"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			slice := Slice{Length: tt.length}
			n, err := slice.Write(tt.data)
			if n != tt.wantN {
				t.Fatalf("Write() count = %d, want %d", n, tt.wantN)
			}
			if tt.wantErr == nil && tt.wantErrText == "" && err != nil {
				t.Fatalf("Write() error = %v, want nil", err)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("Write() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErrText != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErrText)) {
				t.Fatalf("Write() error = %v, want containing %q", err, tt.wantErrText)
			}
			if tt.wantChecksum {
				slice.WriteChecksum()
				if !ChecksumValidate(slice.Body[:slice.Length]) {
					t.Fatal("slice checksum should validate")
				}
			}
			if tt.wantOverflow && slice.Length <= len(slice.Body) {
				t.Fatalf("overflow should mark slice invalid, length = %d", slice.Length)
			}
		})
	}
}

func TestTelomereStreamRoundTrip(t *testing.T) {
	tests := []struct {
		name       string
		input      []byte
		bufferSize int
	}{
		{name: "plain bytes", input: []byte("plain data"), bufferSize: 32},
		{name: "escaped delimiter and escape bytes", input: []byte{'a', ':', ':', '\\', '\\', 'z'}, bufferSize: 2},
		{name: "empty stream", input: nil, bufferSize: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var encoded bytes.Buffer
			encoder := NewTelomereStreamEncoder(&encoded, encodingTelomereLength, tt.bufferSize)
			n, err := encoder.Write(tt.input)
			if err != nil || n != int64(len(tt.input)) {
				t.Fatalf("Write() = (%d, %v), want (%d, nil)", n, err, len(tt.input))
			}
			if n, err := encoder.WriteTelomere(); err != nil || n != encodingTelomereLength {
				t.Fatalf("WriteTelomere() = (%d, %v), want (%d, nil)", n, err, encodingTelomereLength)
			}

			decoder := NewTelomereStreamDecoder(bytes.NewReader(encoded.Bytes()), encodingTelomereLength, 1)
			decoded, err := io.ReadAll(decoder)
			if err != nil {
				t.Fatalf("ReadAll() error = %v", err)
			}
			if !bytes.Equal(decoded, tt.input) {
				t.Fatalf("decoded bytes = %q, want %q", decoded, tt.input)
			}
		})
	}
}

func TestStreamBlocks(t *testing.T) {
	tests := []struct {
		name string
		wire string
		want []string
	}{
		{name: "two blocks and escaped bytes", wire: `first\:\\\\::::::::second::::::::`, want: []string{`first:\\`, `second`}},
		{name: "unterminated final block", wire: `one::::::::two`, want: []string{`one`, `two`}},
		{name: "no block data", wire: `::::::::`, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := make(chan Block, len(tt.want)+1)
			if err := StreamBlocks(out, strings.NewReader(tt.wire)); err != nil {
				t.Fatalf("StreamBlocks() error = %v", err)
			}
			if len(out) != len(tt.want) {
				t.Fatalf("StreamBlocks() emitted %d blocks, want %d", len(out), len(tt.want))
			}
			index := 0
			for i, want := range tt.want {
				block := <-out
				if got := string(block.Body[:block.Length]); got != want {
					t.Errorf("block %d = %q, want %q", i, got, want)
				}
				if block.Index != index {
					t.Errorf("block %d index = %d, want %d", i, block.Index, index)
				}
				index += len(want)
			}
		})
	}

	t.Run("oversized block is rejected", func(t *testing.T) {
		wire := strings.Repeat("x", blockDecodeLimit+1)
		out := make(chan Block, 1)
		if err := StreamBlocks(out, strings.NewReader(wire)); err == nil {
			t.Fatal("StreamBlocks() should reject an oversized block")
		}
	})
}

func TestShardTagWrite(t *testing.T) {
	tag := ShardTag{
		Version:             Version,
		BlockDifferentiator: [4]byte{1, 2, 3, 4},
		RequiredShards:      3,
		RedundantShards:     2,
		Padding:             0x1234,
		BlockSequence:       0x0102030405060708,
		ShardSequence:       0x090a,
	}
	buffer := make([]byte, shardTagSize)
	n, err := tag.Write(buffer)
	if err != nil || n != shardTagSize {
		t.Fatalf("Write() = (%d, %v), want (%d, nil)", n, err, shardTagSize)
	}
	if got := binary.BigEndian.Uint16(buffer[shardTagPaddingPosition:shardTagBlockSequencePosition]); got != tag.Padding {
		t.Fatalf("padding = %#x, want %#x", got, tag.Padding)
	}
	if got := binary.BigEndian.Uint64(buffer[shardTagBlockSequencePosition:shardTagShardSequencePosition]); got != tag.BlockSequence {
		t.Fatalf("block sequence = %#x, want %#x", got, tag.BlockSequence)
	}
	if !ChecksumValidate(buffer) {
		t.Fatal("shard tag checksum should validate")
	}
}

func TestShardEncoderSeal(t *testing.T) {
	var output bytes.Buffer
	payload := []byte("shard payload")
	encoder := NewShardEncoder(&output, crc32.New(tablePolynomial), &ShardTag{Padding: 0x0102})
	encoder.SetBlockSequence(7)
	encoder.SetShardSequence(9)
	if n, err := encoder.Write(payload); err != nil || n != len(payload) {
		t.Fatalf("Write() = (%d, %v), want (%d, nil)", n, err, len(payload))
	}
	if err := encoder.Seal(); err != nil {
		t.Fatalf("Seal() error = %v", err)
	}

	encoded := output.Bytes()
	if !bytes.Equal(encoded[:len(payload)], payload) {
		t.Fatal("encoded stream does not begin with the shard payload")
	}
	tag := encoded[len(payload) : len(payload)+shardTagSize]
	if !ChecksumValidate(tag) {
		t.Fatal("encoded tag checksum should validate after sequence updates")
	}
	if got := binary.BigEndian.Uint16(tag[shardTagPaddingPosition:shardTagBlockSequencePosition]); got != 0x0102 {
		t.Fatalf("encoded padding = %#x, want %#x", got, 0x0102)
	}
	gotChecksum := binary.BigEndian.Uint32(encoded[len(payload)+shardTagSize:])
	if wantChecksum := crc32.Checksum(payload, tablePolynomial); gotChecksum != wantChecksum {
		t.Fatalf("payload checksum = %#x, want %#x", gotChecksum, wantChecksum)
	}
}

func TestShardFamilyOriginalBytes(t *testing.T) {
	tests := []struct {
		name       string
		sequences  []uint8
		wantLength int
		wantError  string
	}{
		{name: "intact data shards in any order", sequences: []uint8{1, 0, 2}, wantLength: 2*blockSize - 3},
		{name: "missing data shard requires recovery", sequences: []uint8{0, 2}, wantError: "Reed-Solomon recovery is not implemented"},
		{name: "too few shards", sequences: []uint8{0}, wantError: "not enough valid shards"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			family := &ShardFamily{}
			for _, sequence := range tt.sequences {
				value := byte('a' + sequence)
				if err := family.Load(makeTestShard(sequence, value, 2, 1, 3)); err != nil {
					t.Fatalf("Load(%d) error = %v", sequence, err)
				}
			}
			got, err := family.OriginalBytes()
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("OriginalBytes() error = %v, want containing %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("OriginalBytes() error = %v", err)
			}
			if len(got) != tt.wantLength {
				t.Fatalf("OriginalBytes() length = %d, want %d", len(got), tt.wantLength)
			}
			if !bytes.Equal(got[:blockSize], bytes.Repeat([]byte{'a'}, blockSize)) || !bytes.Equal(got[blockSize:], bytes.Repeat([]byte{'b'}, blockSize-3)) {
				t.Fatal("OriginalBytes() did not order and trim the intact data shards correctly")
			}
		})
	}
}

func TestShardFamilyRejectsInvalidSlice(t *testing.T) {
	shard := makeTestShard(0, 'a', 1, 0, 0)
	shard.Body[0] ^= 0xff
	family := &ShardFamily{}
	if err := family.Load(shard); err == nil {
		t.Fatal("Load() should reject a shard with an invalid checksum")
	}
}

func makeTestShard(sequence uint8, value byte, required, redundant uint8, padding uint16) *Slice {
	shard := &Slice{Length: SliceSizeLimit}
	for i := 0; i < blockSize; i++ {
		shard.Body[i] = value
	}
	shard.Body[blockSize] = sequence
	shard.Body[blockSize+1] = required
	shard.Body[blockSize+2] = redundant
	binary.BigEndian.PutUint16(shard.Body[blockSize+3:blockSize+5], padding)
	copy(shard.Body[SliceSizeLimit-blockHashSize:], Hash(shard.Body[:SliceSizeLimit-blockHashSize]))
	return shard
}
