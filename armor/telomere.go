package armor

import (
	"bufio"
	"io"
)

const (
	telomereMarkByte   = ':'
	telomereEscapeByte = '\\'
)

type TelomereStreamEncoder struct {
	t []byte
	b []byte
	w io.Writer
}

// NewTelomereStreamEncoder creates a stream encoder. Nonpositive sizing
// arguments use the package defaults.
func NewTelomereStreamEncoder(w io.Writer, telomereLength, bufferSize int) *TelomereStreamEncoder {
	if telomereLength <= 0 {
		telomereLength = encodingTelomereLength
	}
	if bufferSize < 2 {
		bufferSize = blockBufferSize
	}
	telomeres := make([]byte, telomereLength)
	for i := range telomeres {
		telomeres[i] = telomereMarkByte
	}

	return &TelomereStreamEncoder{
		t: telomeres,
		b: make([]byte, bufferSize),
		w: w,
	}
}

// Write escapes escape and telomere bytes while preserving the input byte
// stream. Its count is the number of input bytes whose encoded form was
// written successfully.
func (t *TelomereStreamEncoder) Write(input []byte) (int64, error) {
	var (
		writtenInput int
		bufferedIn   int
		bufferedOut  int
		boundaries   = make([]int, 0, len(t.b))
	)
	flush := func() (int, error) {
		written, err := writeFull(t.w, t.b[:bufferedOut])
		completed := 0
		for _, end := range boundaries {
			if end > written {
				break
			}
			completed++
		}
		if err == nil {
			completed = bufferedIn
		}
		bufferedOut = 0
		bufferedIn = 0
		boundaries = boundaries[:0]
		return completed, err
	}

	for _, c := range input {
		need := 1
		if c == telomereEscapeByte || c == telomereMarkByte {
			need++
		}
		if bufferedOut+need > len(t.b) {
			completed, err := flush()
			writtenInput += completed
			if err != nil {
				return int64(writtenInput), err
			}
		}
		if need == 2 {
			t.b[bufferedOut] = telomereEscapeByte
			bufferedOut++
		}
		t.b[bufferedOut] = c
		bufferedOut++
		bufferedIn++
		boundaries = append(boundaries, bufferedOut)
	}

	completed, err := flush()
	writtenInput += completed
	return int64(writtenInput), err
}

// WriteTelomere writes the configured raw block delimiter.
func (t *TelomereStreamEncoder) WriteTelomere() (int, error) {
	return writeFull(t.w, t.t)
}

type TelomereStreamDecoder struct {
	t        []byte
	r        *bufio.Reader
	pending  []byte
	escaped  bool
	colons   int
	finished bool
	readErr  error
}

// NewTelomereStreamDecoder creates a decoder that unescapes content and drops
// raw telomere delimiters from the stream.
func NewTelomereStreamDecoder(r io.Reader, telomereLength, bufferSize int) *TelomereStreamDecoder {
	if telomereLength <= 0 {
		telomereLength = encodingTelomereLength
	}
	if bufferSize <= 0 {
		bufferSize = blockBufferSize
	}
	telomeres := make([]byte, telomereLength)
	for i := range telomeres {
		telomeres[i] = telomereMarkByte
	}

	return &TelomereStreamDecoder{
		t: telomeres,
		r: bufio.NewReaderSize(r, bufferSize),
	}
}

func (t *TelomereStreamDecoder) Read(out []byte) (int, error) {
	if len(out) == 0 {
		return 0, nil
	}

	written := 0
	for written < len(out) {
		if len(t.pending) > 0 {
			n := copy(out[written:], t.pending)
			written += n
			t.pending = t.pending[n:]
			if written == len(out) {
				return written, nil
			}
			continue
		}
		if t.finished {
			if written > 0 {
				return written, nil
			}
			return 0, t.readErr
		}

		c, err := t.r.ReadByte()
		if err != nil {
			if err == io.EOF {
				if t.escaped {
					t.pending = append(t.pending, telomereEscapeByte)
					t.escaped = false
				}
				for range t.colons {
					t.pending = append(t.pending, telomereMarkByte)
				}
				t.colons = 0
				t.finished = true
				t.readErr = io.EOF
				continue
			}
			t.finished = true
			t.readErr = err
			if written > 0 {
				return written, nil
			}
			return 0, err
		}

		if t.escaped {
			if c != telomereEscapeByte && c != telomereMarkByte {
				t.pending = append(t.pending, telomereEscapeByte)
			}
			t.pending = append(t.pending, c)
			t.escaped = false
			continue
		}
		switch c {
		case telomereEscapeByte:
			for range t.colons {
				t.pending = append(t.pending, telomereMarkByte)
			}
			t.colons = 0
			t.escaped = true
		case telomereMarkByte:
			t.colons++
			if t.colons == len(t.t) {
				t.colons = 0
			}
		default:
			for range t.colons {
				t.pending = append(t.pending, telomereMarkByte)
			}
			t.colons = 0
			t.pending = append(t.pending, c)
		}
	}
	return written, nil
}

func writeFull(w io.Writer, data []byte) (int, error) {
	written := 0
	for written < len(data) {
		n, err := w.Write(data[written:])
		if n < 0 || n > len(data)-written {
			return written, io.ErrShortWrite
		}
		written += n
		if err != nil {
			return written, err
		}
		if n == 0 {
			return written, io.ErrShortWrite
		}
	}
	return written, nil
}
