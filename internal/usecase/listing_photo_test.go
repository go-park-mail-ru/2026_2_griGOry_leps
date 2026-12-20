package usecase

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

func TestListingPhotoRotatesAndResizesPhoneJPEG(t *testing.T) {
	input := listingPhotoJPEG(t)

	// A little-endian EXIF IFD0 with orientation 6 (90 degrees clockwise).
	exif := []byte{
		0xff, 0xe1, 0x00, 0x22, 'E', 'x', 'i', 'f', 0, 0,
		'I', 'I', 42, 0, 8, 0, 0, 0,
		1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0,
	}
	input = bytes.Join([][]byte{input[:2], exif, input[2:]}, nil)
	files, err := prepareListingPhoto(input)
	require.NoError(t, err)
	require.Equal(t, ".jpg", files.extension)
	require.Less(t, len(files.full), len(input))
	require.Less(t, len(files.thumbnail), len(files.full))

	for _, file := range []struct {
		data []byte
		size image.Rectangle
	}{
		{files.full, image.Rect(0, 0, 1200, 1920)},
		{files.thumbnail, image.Rect(0, 0, 400, 640)},
	} {
		img, err := jpeg.Decode(bytes.NewReader(file.data))
		require.NoError(t, err)
		require.Equal(t, file.size, img.Bounds())
		r, _, b, _ := img.At(20, 20).RGBA()
		require.Greater(t, b, r)
		require.NotContains(t, string(file.data), "Exif\x00\x00")
	}
}

func TestListingPhotoKeepsSmallPNGTransparent(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 20, 12))
	pixel := color.NRGBA{R: 184, G: 140, B: 71, A: 96}
	source.SetNRGBA(5, 6, pixel)
	input, err := encodeListingPhoto(source, ".png", listingPhotoQuality)
	require.NoError(t, err)
	files, err := prepareListingPhoto(input)
	require.NoError(t, err)
	require.Empty(t, files.thumbnail)
	img, format, err := image.Decode(bytes.NewReader(files.full))
	require.NoError(t, err)
	require.Equal(t, "png", format)
	require.Equal(t, source.Bounds(), img.Bounds())
	require.Equal(t, pixel, color.NRGBAModel.Convert(img.At(5, 6)))
}

func TestListingPhotoCleansUpBothFilesOnFailure(t *testing.T) {
	failure := errors.New("write failed")
	input := listingPhotoJPEG(t)
	for _, stage := range []string{"thumbnail", "database"} {
		t.Run(stage, func(t *testing.T) {
			e := newListingTestEnv(t)
			var fullName string
			saveFull := e.storage.EXPECT().Save(gomock.Any(), gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, name string, _ []byte) error {
					require.True(t, strings.HasSuffix(name, "-full.jpg"))
					fullName = name
					return nil
				})
			isThumb := gomock.Cond(func(name string) bool {
				url := domain.ListingPhotoThumbnailURL(ListingPhotoURLPrefix + fullName)
				return url == ListingPhotoURLPrefix+name
			})
			saveThumbnail := e.storage.EXPECT().Save(gomock.Any(), isThumb, gomock.Any()).After(saveFull)
			if stage == "thumbnail" {
				saveThumbnail.Return(failure)
			} else {
				saveThumbnail.Return(nil)
				e.repo.EXPECT().CreatePhoto(gomock.Any(), authorID, gomock.Cond(func(url string) bool {
					return url == ListingPhotoURLPrefix+fullName
				})).After(saveThumbnail).Return(int32(0), failure)
			}
			e.storage.EXPECT().Delete(gomock.Any(), gomock.Cond(func(name string) bool { return name == fullName })).Return(nil)
			e.storage.EXPECT().Delete(gomock.Any(), isThumb).Return(nil)
			_, err := e.uc.UploadPhoto(context.Background(), authorID, input)
			require.ErrorIs(t, err, failure)
		})
	}
}

func listingPhotoJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2560, 1600))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 800, 2560, 1600), image.NewUniform(color.RGBA{B: 255, A: 255}), image.Point{}, draw.Src)
	var out bytes.Buffer
	require.NoError(t, jpeg.Encode(&out, img, &jpeg.Options{Quality: 100}))
	return out.Bytes()
}
