package usecase

import (
	"bytes"
	"encoding/binary"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const pngHeaderEnd = 8 + 12 + 13

func cleanJPEG(data []byte) bool {
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xff {
			return false
		}
		marker := data[i+1]
		size := int(binary.BigEndian.Uint16(data[i+2:]))
		if size < 2 || size > len(data)-i-2 {
			return false
		}
		i += size + 2
		switch marker {
		case 0xc0, 0xc4, 0xdb, 0xdd:
		case 0xda:
			for ; i+1 < len(data); i++ {
				if data[i] != 0xff {
					continue
				}
				n := data[i+1]
				if n == 0xd9 {
					return i+2 == len(data)
				}
				if n != 0 && (n < 0xd0 || n > 0xd7) {
					return false
				}
			}
			return false
		default:
			return false
		}
	}
	return false
}

func stripPNGMetadata(data []byte) ([]byte, error) {
	if len(data) < pngHeaderEnd {
		return nil, domain.ErrInvalidImage
	}
	var dst bytes.Buffer
	dst.Write(data[:8])
	for pos := 8; pos+12 <= len(data); {
		n := binary.BigEndian.Uint32(data[pos:])
		if uint64(n) > uint64(len(data)-pos-12) {
			break
		}
		end := pos + int(n) + 12
		switch string(data[pos+4 : pos+8]) {
		case "IHDR", "PLTE", "tRNS", "IDAT":
			dst.Write(data[pos:end])
		case "acTL":
			if n == 8 {
				dst.Write(data[pos:end])
			}
		case "fcTL":
			if n == 26 {
				dst.Write(data[pos:end])
			}
		case "fdAT":
			dst.Write(data[pos:end])
		case "IEND":
			dst.Write(data[pos:end])
			return dst.Bytes(), nil
		}
		pos = end
	}
	return nil, domain.ErrInvalidImage
}
