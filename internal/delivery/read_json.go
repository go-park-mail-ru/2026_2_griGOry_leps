package delivery

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/mailru/easyjson"
	"github.com/mailru/easyjson/jlexer"
)

// Handlers historically accepted the first value in a JSON stream.
func readJSON(r io.Reader, dst easyjson.Unmarshaler) error {
	var raw json.RawMessage
	if err := json.NewDecoder(r).Decode(&raw); err != nil {
		return err
	}
	if !utf8.Valid(raw) {
		return errors.New("invalid request body")
	}
	return easyjson.Unmarshal(raw, dst)
}

// Cart, order, moderation and OnlineConf require exactly one JSON document.
func readSingleJSON(r io.Reader, dst easyjson.Unmarshaler) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if !utf8.Valid(data) || !json.Valid(data) {
		return errors.New("invalid request body")
	}
	return easyjson.Unmarshal(data, dst)
}

func foldJSONField(key string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case 'A' <= r && r <= 'Z':
			return r + ('a' - 'A')
		case r == 'ſ':
			return 's'
		case r == 'K':
			return 'k'
		default:
			return r
		}
	}, key)
}

// These requests distinguish an explicitly null field from an omitted one.
func readFields(l *jlexer.Lexer, field func(string)) {
	if l.IsNull() {
		l.Skip()
		return
	}
	l.Delim('{')
	for l.Ok() && !l.IsDelim('}') {
		key := foldJSONField(l.UnsafeFieldName(false))
		l.WantColon()
		field(key)
		l.WantComma()
	}
	l.Delim('}')
}

func nullableField[T any](l *jlexer.Lexer, value func() T) *T {
	if l.IsNull() {
		l.Skip()
		return nil
	}
	v := value()
	return &v
}

func optionalField[T any](l *jlexer.Lexer, value func() T) domain.Optional[T] {
	v := nullableField(l, value)
	if v == nil {
		return domain.Optional[T]{Set: true, Null: true}
	}
	return domain.Optional[T]{Set: true, Value: *v}
}

func (r *listingRequest) UnmarshalEasyJSON(l *jlexer.Lexer) {
	readFields(l, func(key string) {
		switch key {
		case "category_id":
			r.CategoryID = optionalField(l, l.Int32)
		case "title":
			r.Title = nullableField(l, l.String)
		case "photo_ids":
			r.PhotoIDs = nullableField(l, func() []int32 {
				ids := []int32{}
				l.Delim('[')
				for l.Ok() && !l.IsDelim(']') {
					var id int32
					if l.IsNull() {
						l.Skip()
					} else {
						id = l.Int32()
					}
					ids = append(ids, id)
					l.WantComma()
				}
				l.Delim(']')
				return ids
			})
		case "description":
			r.Description = nullableField(l, l.String)
		case "price":
			r.Price = optionalField(l, l.String)
		case "is_free":
			r.IsFree = nullableField(l, l.Bool)
		case "is_negotiable":
			r.IsNegotiable = nullableField(l, l.Bool)
		case "condition":
			r.Condition = optionalField(l, l.String)
		case "address":
			r.Address = optionalField(l, l.String)
		case "location":
			r.Location = optionalField(l, func() domain.Coordinates {
				var point domain.Coordinates
				readFields(l, func(key string) {
					switch key {
					case "lat":
						point.Lat = nullableField(l, l.Float64)
					case "lon":
						point.Lon = nullableField(l, l.Float64)
					default:
						l.SkipRecursive()
					}
				})
				return point
			})
		case "has_delivery":
			r.HasDelivery = nullableField(l, l.Bool)
		case "publish":
			r.Publish = nullableField(l, l.Bool)
		default:
			l.SkipRecursive()
		}
	})
}

type moderationDecision struct {
	Revision int64
	Reason   string
}

func (r *moderationDecision) UnmarshalEasyJSON(l *jlexer.Lexer) {
	readFields(l, func(key string) {
		switch key {
		case "revision":
			if l.IsNull() {
				l.Skip()
			} else {
				r.Revision = l.Int64()
			}
		case "reason":
			readString(l, &r.Reason)
		default:
			l.AddError(errors.New("unknown moderation field"))
		}
	})
}

type entryCreateRequest struct {
	Scope, Name, Kind string
	Value             json.RawMessage
}

func (r *entryCreateRequest) UnmarshalEasyJSON(l *jlexer.Lexer) {
	readFields(l, func(key string) {
		switch key {
		case "scope":
			readString(l, &r.Scope)
		case "name":
			readString(l, &r.Name)
		case "kind":
			readString(l, &r.Kind)
		case "value":
			r.Value = l.Raw()
		default:
			l.AddError(domain.ErrInvalidOnlineconf)
		}
	})
}

func readString(l *jlexer.Lexer, dst *string) {
	if l.IsNull() {
		l.Skip()
		return
	}
	*dst = l.String()
}

type entryPatchRequest struct{ Scope, Name, Value json.RawMessage }

func (r *entryPatchRequest) UnmarshalEasyJSON(l *jlexer.Lexer) {
	readFields(l, func(key string) {
		switch key {
		case "scope":
			r.Scope = l.Raw()
		case "name":
			r.Name = l.Raw()
		case "value":
			r.Value = l.Raw()
		default:
			l.AddError(domain.ErrInvalidOnlineconf)
		}
	})
}
