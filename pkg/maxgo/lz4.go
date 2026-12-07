package maxgo

import (
	"bytes"
	"fmt"
	"io"
	"log"

	"github.com/pierrec/lz4/v4"
)

// DecompressLZ4 распаковывает сжатый LZ4 блок.
// MAX использует LZ4 Block формат; размер несжатых данных не передаётся явно.
// Стратегия: пробуем буферы нарастающего размера (2x, 4x, 8x, 16x, 32x) пока не успешно.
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
	// Диагностика: логируем первые 8 байт и ошибку для RE
	prefix := src
	if len(prefix) > 8 {
		prefix = src[:8]
	}
	log.Printf("[LZ4] Block decompression failed (srcLen=%d, firstBytes=%v): %v — trying frame format", len(src), prefix, lastErr)

	// Пробуем LZ4 Frame format (с magic number 0x04224D18)
	reader := lz4.NewReader(bytes.NewReader(src))
	decompressed, err := io.ReadAll(reader)
	if err == nil && len(decompressed) > 0 {
		log.Printf(" [LZ4] Frame format decompression succeeded: %d bytes", len(decompressed))
		return decompressed, nil
	}

	// Резервный кастомный декодер из JavaScript бандла MAX
	return decompressCustomLZ4(src, len(src)*8)
}

// decompressCustomLZ4 — реализация алгоритма распаковки LZ4 из JavaScript бандла MAX.
func decompressCustomLZ4(src []byte, uncompressedSize int) ([]byte, error) {
	const si = 4
	const ci = 15
	const wi = 15
	const yi = 4

	dst := make([]byte, uncompressedSize)
	r := len(src)
	i := 0
	a := 0

	for i < r {
		o := src[i]
		i++
		s := int(o >> si)

		if s == wi {
			var t byte
			for {
				if i >= r {
					break
				}
				t = src[i]
				i++
				s += int(t)
				if t != 255 {
					break
				}
			}
		}

		if i+s > r || a+s > uncompressedSize {
			break
		}

		if i+s == r {
			copy(dst[a:a+s], src[i:i+s])
			a += s
			break
		}

		copy(dst[a:a+s], src[i:i+s])
		i += s
		a += s

		if i+2 > r {
			break
		}

		c := int(src[i]) | (int(src[i+1]) << 8)
		i += 2

		if c == 0 || c > a {
			break
		}

		l := int(o&ci) + yi
		if int(o&ci) == ci {
			var t byte
			for {
				if i >= r {
					break
				}
				t = src[i]
				i++
				l += int(t)
				if t != 255 {
					break
				}
			}
		}

		if a+l > uncompressedSize {
			break
		}

		u := a - c
		if c >= l {
			copy(dst[a:a+l], dst[u:u+l])
			a += l
		} else {
			for e := 0; e < l; e++ {
				dst[a+e] = dst[u+e]
			}
			a += l
		}
	}

	if a == 0 {
		return nil, fmt.Errorf("lz4 custom decompression failed to produce data")
	}

	return dst[:a], nil
}
