package armor

import (
	"bufio"
	"errors"
	"io"
)

const (
	encodingEscapeRune     = '\\'
	encodingTelomereRune   = ':'
	encodingTelomereLength = 8
)

// StreamBlocks decodes telomere-separated blocks from r and sends them to out.
// Escaped escape and telomere bytes are unescaped. A final unterminated block
// is emitted at EOF.
func StreamBlocks(out chan<- Block, r io.Reader) error {
	reader := bufio.NewReader(r)
	current := make([]byte, 0, blockDecodeLimit)
	blockIndex := 0
	pendingTelomeres := 0
	escaped := false

	appendByte := func(b byte) error {
		if len(current) == blockDecodeLimit {
			return errors.New("decoded block exceeds maximum size")
		}
		current = append(current, b)
		return nil
	}
	flushTelomeres := func() error {
		for range pendingTelomeres {
			if err := appendByte(encodingTelomereRune); err != nil {
				return err
			}
		}
		pendingTelomeres = 0
		return nil
	}
	flushBlock := func() {
		if len(current) == 0 {
			return
		}
		var block Block
		copy(block.Body[:], current)
		block.Length = len(current)
		block.Index = blockIndex
		out <- block
		blockIndex += len(current)
		current = current[:0]
	}

	for {
		c, err := reader.ReadByte()
		if err != nil {
			if err != io.EOF {
				return err
			}
			if escaped {
				if err := appendByte(encodingEscapeRune); err != nil {
					return err
				}
			}
			if err := flushTelomeres(); err != nil {
				return err
			}
			flushBlock()
			return nil
		}

		if escaped {
			if c != encodingEscapeRune && c != encodingTelomereRune {
				if err := appendByte(encodingEscapeRune); err != nil {
					return err
				}
			}
			if err := appendByte(c); err != nil {
				return err
			}
			escaped = false
			continue
		}

		switch c {
		case encodingEscapeRune:
			if err := flushTelomeres(); err != nil {
				return err
			}
			escaped = true
		case encodingTelomereRune:
			pendingTelomeres++
			if pendingTelomeres == encodingTelomereLength {
				flushBlock()
				pendingTelomeres = 0
			}
		default:
			if err := flushTelomeres(); err != nil {
				return err
			}
			if err := appendByte(c); err != nil {
				return err
			}
		}
	}
}
