package maxgo

import (
	"bytes"
	"fmt"
	"io"
	"log"

	"github.com/pierrec/lz4/v4"
)

// DecompressLZ4 decompresses a raw LZ4 block payload.
// Because MAX omits the exact uncompressed size, growing output buffers (2x..32x) are tried first,
// falling back to LZ4 frame format and a standalone block decoder.
func DecompressLZ4(src []byte, _ int) ([]byte, error) {
	var lastErr error
	for _, multiplier := range []int{2, 4, 8, 16, 32} {
		dst := make([]byte, len(src)*multiplier)
		n, err := lz4.UncompressBlock(src, dst)
		if err == nil && n > 0 {
			return dst[:n], nil
		}
		lastErr = err
	}
	log.Printf("[LZ4] Block decompression failed (srcLen=%d): %v; trying frame format", len(src), lastErr)

	reader := lz4.NewReader(bytes.NewReader(src))
	decompressed, err := io.ReadAll(reader)
	if err == nil && len(decompressed) > 0 {
		return decompressed, nil
	}

	return decompressCustomLZ4(src, len(src)*8)
}

func decompressCustomLZ4(src []byte, uncompressedSize int) ([]byte, error) {
	const (
		literalShift = 4
		matchMask    = 15
		literalMask  = 15
		minMatchLen  = 4
	)

	dst := make([]byte, uncompressedSize)
	srcLen := len(src)
	srcPos := 0
	dstPos := 0

	for srcPos < srcLen {
		token := src[srcPos]
		srcPos++
		literalLen := int(token >> literalShift)

		if literalLen == literalMask {
			for srcPos < srcLen {
				ext := src[srcPos]
				srcPos++
				literalLen += int(ext)
				if ext != 255 {
					break
				}
			}
		}

		if srcPos+literalLen > srcLen || dstPos+literalLen > uncompressedSize {
			break
		}

		copy(dst[dstPos:dstPos+literalLen], src[srcPos:srcPos+literalLen])
		srcPos += literalLen
		dstPos += literalLen

		if srcPos == srcLen || srcPos+2 > srcLen {
			break
		}

		matchOffset := int(src[srcPos]) | (int(src[srcPos+1]) << 8)
		srcPos += 2

		if matchOffset == 0 || matchOffset > dstPos {
			break
		}

		matchLen := int(token&matchMask) + minMatchLen
		if int(token&matchMask) == matchMask {
			for srcPos < srcLen {
				ext := src[srcPos]
				srcPos++
				matchLen += int(ext)
				if ext != 255 {
					break
				}
			}
		}

		if dstPos+matchLen > uncompressedSize {
			break
		}

		matchPos := dstPos - matchOffset
		if matchOffset >= matchLen {
			copy(dst[dstPos:dstPos+matchLen], dst[matchPos:matchPos+matchLen])
		} else {
			for i := 0; i < matchLen; i++ {
				dst[dstPos+i] = dst[matchPos+i]
			}
		}
		dstPos += matchLen
	}

	if dstPos == 0 {
		return nil, fmt.Errorf("lz4 custom decompression failed to produce data")
	}

	return dst[:dstPos], nil
}
