package usecase

import (
	"bytes"
	"encoding/binary"
	"image"
)

const pngHeaderEnd = 8 + 12 + 13

type listingPhotoColor struct {
	chunks         [][]byte
	insertionPoint int
}

func readListingPhotoColor(data []byte, ext string, img image.Image) (listingPhotoColor, bool) {
	if ext == ".jpg" {
		// The standard JPEG encoder does not write CMYK. Its simple RGB conversion cannot
		// reproduce a CMYK profile, so keep the original file for those photos.
		_, cmyk := img.(*image.CMYK)
		return listingPhotoColor{chunks: jpegProfileSegments(data), insertionPoint: 2}, !cmyk
	}

	chunks, hasProfile := pngColorChunks(data)
	grayInput := data[25] == 0 || data[25] == 4
	switch img.(type) {
	case *image.Gray, *image.Gray16:
		return listingPhotoColor{chunks: chunks, insertionPoint: pngHeaderEnd}, true
	}
	// A grayscale PNG with transparency decodes as RGBA. Its grayscale ICC profile
	// cannot be attached to a color PNG.
	return listingPhotoColor{chunks: chunks, insertionPoint: pngHeaderEnd}, !hasProfile || !grayInput
}

func jpegProfileSegments(data []byte) [][]byte {
	const profileID = "ICC_PROFILE\x00"

	var chunks [][]byte
	for off := 2; off+4 <= len(data) && data[off] == 0xff; {
		for off+1 < len(data) && data[off+1] == 0xff {
			off++
		}
		if off+4 > len(data) {
			break
		}
		marker := data[off+1]
		if marker == 0xda || marker == 0xd9 { // Start of scan or end of image.
			break
		}
		if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			off += 2 // Standalone markers have no length.
			continue
		}
		length := int(binary.BigEndian.Uint16(data[off+2:]))
		end := off + 2 + length
		if length < 2 || end > len(data) {
			break
		}
		payload := data[off+4 : end]
		if marker == 0xe2 && len(payload) >= len(profileID)+2 && bytes.HasPrefix(payload, []byte(profileID)) {
			// Keeping the whole APP2 segment preserves the sequence number and count.
			chunks = append(chunks, data[off:end])
		}
		off = end
	}
	return chunks
}

func pngColorChunks(data []byte) (chunks [][]byte, hasProfile bool) {
	for off := pngHeaderEnd; off+12 <= len(data); {
		length := uint64(binary.BigEndian.Uint32(data[off:]))
		if length > uint64(len(data)-off-12) {
			break
		}
		end := off + 12 + int(length)
		switch string(data[off+4 : off+8]) {
		case "IDAT", "IEND":
			return chunks, hasProfile
		case "iCCP":
			hasProfile = true
			chunks = append(chunks, data[off:end])
		case "sRGB", "gAMA", "cHRM", "cICP":
			chunks = append(chunks, data[off:end])
		}
		off = end
	}
	return chunks, hasProfile
}

func (c listingPhotoColor) apply(encoded []byte) []byte {
	if len(c.chunks) == 0 {
		return encoded
	}
	parts := make([][]byte, 0, len(c.chunks)+2)
	parts = append(parts, encoded[:c.insertionPoint])
	parts = append(parts, c.chunks...)
	parts = append(parts, encoded[c.insertionPoint:])
	return bytes.Join(parts, nil)
}
