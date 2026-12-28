package iq

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
)

// readBufferSize is the buffer between the disk and the caller.
const readBufferSize = 64 * 1024

// Reader reads a recording of an IQ stream.
type Reader struct {
	file   *os.File
	in     io.Reader
	size   int64 // the bytes of the samples
	buffer []byte
}

// NewReader opens a recording.
func NewReader(filename string) (*Reader, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("cannot open the IQ file %s: %w", filename, err)
	}

	in := bufio.NewReaderSize(file, readBufferSize)
	size, isWAV, err := readWAVHeader(in)
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("cannot read the WAV header of %s: %w", filename, err)
	}
	if isWAV {
		return &Reader{file: file, in: io.LimitReader(in, size), size: size}, nil
	}

	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("cannot read the size of %s: %w", filename, err)
	}
	return &Reader{file: file, in: in, size: info.Size()}, nil
}

func readWAVHeader(in *bufio.Reader) (int64, bool, error) {
	// A recording has no header, and the data chunk of a WAV file with 32-bit float samples on 2
	// channels holds the same layout, so tools/iqgen.py --float of vail-decoder makes input for a
	// replay.
	header, err := in.Peek(12)
	if err != nil || string(header[0:4]) != "RIFF" || string(header[8:12]) != "WAVE" {
		// the samples of a recording are near ±1, and "RIFF" is approximately 12690 as float32
		return 0, false, nil
	}
	in.Discard(12)

	formatOK := false
	for {
		var chunk [8]byte
		if _, err := io.ReadFull(in, chunk[:]); err != nil {
			return 0, true, fmt.Errorf("no data chunk: %w", err)
		}
		size := int64(binary.LittleEndian.Uint32(chunk[4:]))
		switch string(chunk[0:4]) {
		case "fmt ":
			body := make([]byte, size+size%2)
			if _, err := io.ReadFull(in, body); err != nil {
				return 0, true, err
			}
			formatOK = isIQFormat(body)
		case "data":
			if !formatOK {
				return 0, true, fmt.Errorf("the samples must be 32-bit float on 2 channels")
			}
			return size, true, nil
		default:
			if _, err := in.Discard(int(size + size%2)); err != nil {
				return 0, true, err
			}
		}
	}
}

func isIQFormat(fmtChunk []byte) bool {
	const ieeeFloat = 3
	if len(fmtChunk) < 16 {
		return false
	}
	format := binary.LittleEndian.Uint16(fmtChunk[0:])
	channels := binary.LittleEndian.Uint16(fmtChunk[2:])
	bits := binary.LittleEndian.Uint16(fmtChunk[14:])
	return format == ieeeFloat && channels == 2 && bits == 32
}

// ReadIQ fills the given slice with interleaved IQ samples and gives the count of the values that it
// filled in. That count is even, because a value of I without its value of Q is no sample. The
// error is io.EOF at the end of the file, and the count of that last call can still be above 0.
func (r *Reader) ReadIQ(samples []float32) (int, error) {
	size := 4 * len(samples)
	if cap(r.buffer) < size {
		r.buffer = make([]byte, size)
	}
	r.buffer = r.buffer[:size]

	read, err := io.ReadFull(r.in, r.buffer)
	if err == io.ErrUnexpectedEOF {
		// the file ended in the middle of the slice, which is the usual case for the last call
		err = io.EOF
	}

	count := read / 4
	count -= count % 2

	for i := range count {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(r.buffer[4*i:]))
	}

	return count, err
}

// IQSamples gives the count of the IQ samples of the whole file.
func (r *Reader) IQSamples() int64 {
	return r.size / SampleSize
}

func (r *Reader) Close() error {
	return r.file.Close()
}
