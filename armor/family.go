package armor

import (
	"errors"
	"fmt"
	"sort"
)

// ShardFamily is a collection of shards from which original bytes can be
// recovered. Metadata values are resolved by taking their median.
type ShardFamily struct {
	shards                                []familyShard
	accumulatedRequiredShardsMetaRecords  []uint8
	accumulatedRedundantShardsMetaRecords []uint8
	accumulatedPaddingLengthMetaRecords   []uint16
}

type familyShard struct {
	sequence uint8
	data     []byte
}

// Load validates and associates a Slice with this family.
func (s *ShardFamily) Load(slice *Slice) error {
	if slice == nil {
		return errors.New("cannot load a nil shard slice")
	}
	if slice.Length != SliceSizeLimit {
		return fmt.Errorf("invalid shard length %d: want %d", slice.Length, SliceSizeLimit)
	}
	if !ChecksumValidate(slice.Body[:slice.Length]) {
		return errors.New("invalid shard checksum")
	}

	sequence := slice.Body[blockSize]
	required := slice.Body[blockSize+1]
	redundant := slice.Body[blockSize+2]
	padding := uint16(slice.Body[blockSize+3])<<8 | uint16(slice.Body[blockSize+4])
	if required == 0 {
		return errors.New("required shard count must be greater than zero")
	}
	if int(required)+int(redundant) > shardLimit {
		return fmt.Errorf("invalid shard counts: %d required and %d redundant exceed limit %d", required, redundant, shardLimit)
	}
	for _, shard := range s.shards {
		if shard.sequence == sequence {
			return fmt.Errorf("duplicate shard sequence %d", sequence)
		}
	}

	data := append([]byte(nil), slice.Body[:blockSize]...)
	s.shards = append(s.shards, familyShard{sequence: sequence, data: data})
	s.accumulatedRequiredShardsMetaRecords = append(s.accumulatedRequiredShardsMetaRecords, required)
	s.accumulatedRedundantShardsMetaRecords = append(s.accumulatedRedundantShardsMetaRecords, redundant)
	s.accumulatedPaddingLengthMetaRecords = append(s.accumulatedPaddingLengthMetaRecords, padding)
	return nil
}

// OriginalBytes returns the data represented by intact data shards. It does
// not attempt Reed-Solomon recovery when an original shard is missing.
func (s *ShardFamily) OriginalBytes() ([]byte, error) {
	if len(s.shards) == 0 {
		return nil, errors.New("shard family is empty")
	}

	requiredRecords := append([]uint8(nil), s.accumulatedRequiredShardsMetaRecords...)
	redundantRecords := append([]uint8(nil), s.accumulatedRedundantShardsMetaRecords...)
	paddingRecords := append([]uint16(nil), s.accumulatedPaddingLengthMetaRecords...)
	required := medianUint8(requiredRecords)
	redundant := medianUint8(redundantRecords)
	padding := medianUint16(paddingRecords)
	if int(required)+int(redundant) > shardLimit {
		return nil, fmt.Errorf("invalid shard counts: %d required and %d redundant exceed limit %d", required, redundant, shardLimit)
	}
	if len(s.shards) < int(required) {
		return nil, fmt.Errorf("not enough valid shards: got %d, need %d", len(s.shards), required)
	}

	shards := append([]familyShard(nil), s.shards...)
	sort.Slice(shards, func(i, j int) bool {
		return shards[i].sequence < shards[j].sequence
	})
	bySequence := make(map[uint8][]byte, len(shards))
	for _, shard := range shards {
		bySequence[shard.sequence] = shard.data
	}

	result := make([]byte, 0, int(required)*blockSize)
	for sequence := 0; sequence < int(required); sequence++ {
		data, ok := bySequence[uint8(sequence)]
		if !ok {
			return nil, fmt.Errorf("missing original shard %d; Reed-Solomon recovery is not implemented", sequence)
		}
		result = append(result, data...)
	}
	if int(padding) > len(result) {
		return nil, fmt.Errorf("padding length %d exceeds recovered data length %d", padding, len(result))
	}
	return result[:len(result)-int(padding)], nil
}
