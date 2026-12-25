package usecase

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	"github.com/bep/imagemeta"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const (
	listingPhotoMaxSide = 1920
	listingThumbMaxSide = 640
	listingPhotoQuality = 85
	listingThumbQuality = 76
)

type listingPhotoFiles struct {
	extension string
	full      []byte
	thumbnail []byte
}

func prepareListingPhoto(data []byte) (listingPhotoFiles, error) {
	files, img, err := prepareUpload(data, listingPhotoMaxSide)
	if err != nil {
		return listingPhotoFiles{}, err
	}
	if bounds := img.Bounds(); max(bounds.Dx(), bounds.Dy()) > listingThumbMaxSide {
		preview, err := encodeListingPhoto(fitListingPhoto(img, listingThumbMaxSide), files.extension, listingThumbQuality)
		if err != nil {
			return listingPhotoFiles{}, fmt.Errorf("encode listing thumbnail: %w", err)
		}
		if len(preview) < len(files.full) {
			files.thumbnail = preview
		}
	}
	return files, nil
}

func SanitizeUpload(data []byte) (clean []byte, extension string, err error) {
	files, _, err := prepareUpload(data, 0)
	return files.full, files.extension, err
}

func prepareUpload(data []byte, maxSide int) (listingPhotoFiles, image.Image, error) {
	ext, err := uploadImageExtension(data)
	if err != nil {
		return listingPhotoFiles{}, nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return listingPhotoFiles{}, nil, domain.ErrInvalidImage
	}
	format := imagemeta.JPEG
	if ext == ".png" {
		format = imagemeta.PNG
	}
	var orientation uint16
	// Missing or malformed optional metadata does not make the decoded photo invalid.
	meta, _ := imagemeta.Decode(imagemeta.Options{
		R:           bytes.NewReader(data),
		ImageFormat: format,
		Sources:     imagemeta.EXIF | imagemeta.CONFIG,
		ShouldHandleTag: func(tag imagemeta.TagInfo) bool {
			return tag.Namespace == "IFD0" && tag.Tag == "Orientation"
		},
		HandleTag: func(tag imagemeta.TagInfo) error {
			orientation, _ = tag.Value.(uint16)
			return nil
		},
	})
	bounds := img.Bounds()
	resize := maxSide > 0 && max(bounds.Dx(), bounds.Dy()) > maxSide
	rotate := orientation >= 2 && orientation <= 8
	if resize {
		img = fitListingPhoto(img, maxSide)
	}
	img = orientListingPhoto(img, orientation)
	files := listingPhotoFiles{extension: ext}
	if ext == ".png" && ((!resize && !rotate) || meta.ImageConfig.FrameCount > 1) {
		files.full, err = stripPNGMetadata(data)
	} else {
		cleanOriginal := ext == ".jpg" && !resize && !rotate && cleanJPEG(data)
		if cleanOriginal && maxSide == 0 {
			files.full = data
			return files, img, nil
		}
		files.full, err = encodeListingPhoto(img, ext, listingPhotoQuality)
		if cleanOriginal && len(data) <= len(files.full) {
			files.full = data
		}
	}
	if err != nil {
		return listingPhotoFiles{}, nil, fmt.Errorf("sanitize upload: %w", err)
	}
	return files, img, nil
}

func fitListingPhoto(src image.Image, maxSide int) image.Image {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	longest := max(width, height)
	if longest <= maxSide {
		return src
	}
	scale := float64(maxSide) / float64(longest)
	width = max(1, int(float64(width)*scale+0.5))
	height = max(1, int(float64(height)*scale+0.5))
	dst := newPhotoCanvas(src, image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, bounds, draw.Src, nil)
	return dst
}

func orientListingPhoto(src image.Image, orientation uint16) image.Image {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	w, h := float64(width), float64(height)
	var transform f64.Aff3
	switch orientation {
	case 2:
		transform = f64.Aff3{-1, 0, w, 0, 1, 0}
	case 3:
		transform = f64.Aff3{-1, 0, w, 0, -1, h}
	case 4:
		transform = f64.Aff3{1, 0, 0, 0, -1, h}
	case 5:
		transform = f64.Aff3{0, 1, 0, 1, 0, 0}
	case 6:
		transform = f64.Aff3{0, -1, h, 1, 0, 0}
	case 7:
		transform = f64.Aff3{0, -1, h, -1, 0, w}
	case 8:
		transform = f64.Aff3{0, 1, 0, -1, 0, w}
	default:
		return src
	}
	if orientation >= 5 {
		width, height = height, width
	}
	dst := newPhotoCanvas(src, image.Rect(0, 0, width, height))
	draw.NearestNeighbor.Transform(dst, transform, src, bounds, draw.Src, nil)
	return dst
}

func encodeListingPhoto(img image.Image, ext string, quality int) ([]byte, error) {
	var out bytes.Buffer
	if ext == ".png" {
		err := png.Encode(&out, img)
		return out.Bytes(), err
	}
	err := jpeg.Encode(&out, img, &jpeg.Options{Quality: quality})
	return out.Bytes(), err
}

func newPhotoCanvas(src image.Image, bounds image.Rectangle) draw.Image {
	switch src.(type) {
	case *image.Gray:
		return image.NewGray(bounds)
	case *image.Gray16:
		return image.NewGray16(bounds)
	case *image.NRGBA64, *image.RGBA64:
		return image.NewNRGBA64(bounds)
	default:
		return image.NewNRGBA(bounds)
	}
}
