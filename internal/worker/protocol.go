package worker

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/eternasuno/moon-feed/internal/sandbox"
)

const (
	frameHeaderBytes = 4
	// frameOverhead covers protocol overhead and fixed-size payloads.
	frameOverhead = 32 << 20
	// startFrameLimit bounds the Start frame, which precedes the limits it carries.
	startFrameLimit = 4 << 20
)

var errFrameTooLarge = errors.New("worker frame exceeds the size limit")
var errTrailerTooLarge = errors.New("worker XML trailer exceeds the size limit")

// frameLimit also accounts for the narrower frame length prefix.
func frameLimit(lim sandbox.Limits) uint64 {
	return min(trailerLimit(lim), math.MaxUint32)
}

func trailerLimit(lim sandbox.Limits) uint64 {
	const maxMemory = (math.MaxUint64 - frameOverhead) / 4
	if lim.Memory > maxMemory {
		return math.MaxUint64
	}

	return 4*lim.Memory + frameOverhead
}

// writeFrame encodes f as a big-endian length prefix followed by one gob message.
func writeFrame(w io.Writer, f *frame, limit uint64) error {
	var buf bytes.Buffer
	buf.Write(make([]byte, frameHeaderBytes))
	if err := gob.NewEncoder(&buf).Encode(f); err != nil {
		return fmt.Errorf("encode worker frame: %w", err)
	}

	size := uint64(buf.Len() - frameHeaderBytes)
	if size > min(limit, math.MaxUint32) {
		return errFrameTooLarge
	}

	binary.BigEndian.PutUint32(buf.Bytes(), uint32(size)) // #nosec G115 -- size is checked against MaxUint32 above.
	if _, err := w.Write(buf.Bytes()); err != nil {
		return fmt.Errorf("write worker frame: %w", err)
	}

	return nil
}

// readFrame reads one frame. It returns io.EOF unwrapped when the stream ends between frames.
func readFrame(r io.Reader, limit uint64) (frame, error) {
	var header [frameHeaderBytes]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return frame{}, io.EOF
		}

		return frame{}, fmt.Errorf("read worker frame header: %w", err)
	}

	size := binary.BigEndian.Uint32(header[:])
	if uint64(size) > min(limit, math.MaxInt) {
		return frame{}, errFrameTooLarge
	}

	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}

		return frame{}, fmt.Errorf("read worker frame body: %w", err)
	}

	var f frame
	if err := gob.NewDecoder(bytes.NewReader(body)).Decode(&f); err != nil {
		// The body was read in full. Gob EOF indicates a malformed message, not a closed pipe.
		return frame{}, errors.New("decode worker frame: " + err.Error())
	}

	return f, nil
}
