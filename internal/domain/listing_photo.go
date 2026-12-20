package domain

import "regexp"

const ListingPhotoURLPrefix = "/uploads/listings/"

var listingPhotoWithThumbnail = regexp.MustCompile(`^(` + ListingPhotoURLPrefix + `[a-f0-9]{32})-full(\.jpg|\.png)$`)

// ListingPhotoThumbnailURL returns the original URL for legacy and small photos.
func ListingPhotoThumbnailURL(url string) string {
	if parts := listingPhotoWithThumbnail.FindStringSubmatch(url); parts != nil {
		return parts[1] + "-thumb" + parts[2]
	}
	return url
}
