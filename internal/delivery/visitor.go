package delivery

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const (
	visitorCookieName   = "visitor_id"
	visitorCookieMaxAge = 365 * 24 * 60 * 60
	guestViewsPerMinute = 30
)

var visitorIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (h *ListingHandler) viewer(w http.ResponseWriter, r *http.Request) domain.Viewer {
	if userID := userIDFromContext(r.Context()); userID != 0 {
		return domain.Viewer{UserID: userID}
	}

	visitorID := ensureVisitorID(w, r, h.cookieSecure)

	if ok, _ := h.guestViews.Allow(clientIP(r), time.Now()); !ok {
		return domain.Viewer{}
	}

	return domain.Viewer{VisitorID: visitorID}
}

func visitorIDFromCookie(r *http.Request) string {
	if c, err := r.Cookie(visitorCookieName); err == nil && visitorIDPattern.MatchString(c.Value) {
		return c.Value
	}
	return ""
}

func ensureVisitorID(w http.ResponseWriter, r *http.Request, secure bool) string {
	if id := visitorIDFromCookie(r); id != "" {
		return id
	}

	id := newVisitorID()

	http.SetCookie(w, &http.Cookie{
		Name:     visitorCookieName,
		Value:    id,
		Path:     "/",
		MaxAge:   visitorCookieMaxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})

	return id
}

func newVisitorID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
