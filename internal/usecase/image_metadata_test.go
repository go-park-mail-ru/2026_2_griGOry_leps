package usecase

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"testing"

	"github.com/stretchr/testify/require"
)

func pngTestChunk(kind string, value []byte) []byte {
	data := binary.BigEndian.AppendUint32(nil, uint32(len(value)))
	data = append(data, kind...)
	data = append(data, value...)
	return binary.BigEndian.AppendUint32(data, crc32.ChecksumIEEE(data[4:]))
}

func TestSmallPNGAndAvatarStripPrivateChunks(t *testing.T) {
	src := pngBytes(t)
	decorated := bytes.Join([][]byte{
		src[:pngHeaderEnd],
		pngTestChunk("tEXt", []byte("Author\x00private-author")),
		pngTestChunk("iTXt", []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00private-location")),
		pngTestChunk("eXIf", []byte("private-device")),
		src[pngHeaderEnd:], []byte("private-trailer"),
	}, nil)
	files, err := prepareListingPhoto(decorated)
	require.NoError(t, err)
	require.Equal(t, src, files.full)

	env := newProfileTestEnv(t)
	name := expectAvatarSave(env, src, ".png")
	expectAvatarUpdate(env, name, "")
	_, err = env.uc.UploadAvatar(t.Context(), env.userID, decorated)
	require.NoError(t, err)
}

func TestSmallJPEGAndAvatarStripMetadata(t *testing.T) {
	src, err := encodeListingPhoto(image.NewGray(image.Rect(0, 0, 23, 14)), ".jpg", 30)
	require.NoError(t, err)
	for _, tc := range []struct {
		kind byte
		text string
	}{
		{0xe1, "Exif\x00\x00private-gps"},
		{0xe1, "http://ns.adobe.com/xap/1.0/\x00private-author"},
		{0xed, "Photoshop 3.0\x00private-iptc"},
		{0xfe, "private-comment"},
	} {
		tag := binary.BigEndian.AppendUint16([]byte{0xff, tc.kind}, uint16(2+len(tc.text)))
		tag = append(tag, tc.text...)
		decorated := bytes.Join([][]byte{src[:2], tag, src[2:]}, nil)
		clean, ext, err := SanitizeUpload(decorated)
		require.NoError(t, err)
		require.Equal(t, ".jpg", ext)
		require.NotContains(t, string(clean), "private-")
		again, _, err := SanitizeUpload(clean)
		require.NoError(t, err)
		require.Equal(t, clean, again)
		files, err := prepareListingPhoto(decorated)
		require.NoError(t, err)
		require.NotContains(t, string(files.full), "private-")
		decoded, _, err := image.Decode(bytes.NewReader(files.full))
		require.NoError(t, err)
		require.Equal(t, image.Rect(0, 0, 23, 14), decoded.Bounds())
	}
	trailer := append(bytes.Clone(src), "private-trailer"...)
	clean, _, err := SanitizeUpload(trailer)
	require.NoError(t, err)
	require.NotContains(t, string(clean), "private-")
}

func TestAnimatedPNGKeptWithoutText(t *testing.T) {
	src := pngBytes(t)
	frame := func(seq uint32) []byte {
		data := binary.BigEndian.AppendUint32(nil, seq)
		data = append(data, src[16:24]...)
		return pngTestChunk("fcTL", append(data, make([]byte, 14)...))
	}
	idat := src[pngHeaderEnd : len(src)-12]
	require.Equal(t, "IDAT", string(idat[4:8]))
	payload := append([]byte{0, 0, 0, 2}, idat[8:len(idat)-4]...)
	animation := bytes.Join([][]byte{
		src[:pngHeaderEnd],
		pngTestChunk("acTL", []byte{0, 0, 0, 2, 0, 0, 0, 0}),
		frame(0), idat, frame(1), pngTestChunk("fdAT", payload), src[len(src)-12:],
	}, nil)
	withText := bytes.Join([][]byte{animation[:pngHeaderEnd], pngTestChunk("tEXt", []byte("Author\x00private")), animation[pngHeaderEnd:]}, nil)
	clean, ext, err := SanitizeUpload(withText)
	require.NoError(t, err)
	require.Equal(t, ".png", ext)
	require.Equal(t, animation, clean)
}
