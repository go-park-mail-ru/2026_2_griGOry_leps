package repository

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/delivery"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gateway"
	adsv1 "github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gen/ads/v1"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/onlineconf"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/usecase"
)

func TestPublishedSearch(t *testing.T) {
	db := newTestPool(t)

	_, err := db.Exec(`
		INSERT INTO user_account (first_name, email, phone_number, password_hash)
		VALUES ('Test', 'test@example.org', '+79990000001', 'unused');

		INSERT INTO category (category_id, parent_id, name, slug) OVERRIDING SYSTEM VALUE
		VALUES (1001, NULL, 'Техника', 'test-electronics'), (1002, NULL, 'Книги', 'test-books'),
		       (1003, 1001, 'Фото', 'test-photo'), (1004, 1003, 'Камеры', 'test-cameras');

		INSERT INTO ad (user_id, title, description, status, price, published_at, category_id, city, has_delivery)
		VALUES
			(1, 'Камера A', '',           'active',     100, '2026-01-01', 1001, 'Москва', true),
			(1, 'Комплект', 'КАМЕРА 4K', 'active',     200, '2026-01-01', 1004, 'Пермь',  false),
			(1, 'Камера C', '',           'draft',      300, NULL,         1004, 'Москва', false),
			(1, 'Книга',    '',           'active',     400, '2026-02-01', 1002, 'Москва', true),
			(1, 'Камера D', '',           'closed',     500, '2026-03-01', 1003, 'Москва', false),
			(1, 'Камера E', '',           'moderation', 100, NULL,         1004, 'Москва', true),
			(1, 'Камера F', '',           'rejected',   100, NULL,         1001, 'Москва', true);
		UPDATE ad SET latitude=55.83234, longitude=37.41876 WHERE title LIKE 'Камера %';
		INSERT INTO ad_image (ad_id, user_id, url)
		SELECT id, user_id, '/camera.jpg' FROM ad WHERE title='Камера A';
	`)
	require.NoError(t, err)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := grpc.NewServer()
	ads := usecase.NewAdUsecase(NewAdRepository(db))
	adsv1.RegisterAdsServiceServer(server, delivery.NewAdsGRPCServer(ads, usecase.NewSellerUsecase(NewSellerRepository(db), emptyDirectory{})))

	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient(
		listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	router := delivery.NewSearchRouter("", adsv1.NewAdsServiceClient(conn), nil, onlineconf.NewSearchCache(""))

	tests := []struct {
		name   string
		query  string
		titles []string
		total  int
	}{
		{"первая страница", "?q=+кАмЕрА+&limit=1", []string{"Комплект"}, 2},
		{"вторая страница", "?q=камера&limit=1&offset=1", []string{"Камера A"}, 2},
		{"за последней страницей", "?q=камера&offset=2", []string{}, 2},
		{"пустой запрос", "", []string{"Книга", "Комплект", "Камера A"}, 3},
		{"одни пробелы", "?q=+++", []string{"Книга", "Комплект", "Камера A"}, 3},
		{"нет совпадений", "?q=телефон", []string{}, 0},
		{"город, цена и доставка", "?q=камера&city=москва&price_min=1&price_max=1.50&has_delivery=true", []string{"Камера A"}, 1},
		{"цена ровно на обеих границах", "?price_min=2&price_max=2", []string{"Комплект"}, 1},
		{"явно без доставки", "?q=камера&has_delivery=false", []string{"Комплект"}, 1},
		{"категория и сортировка", "?category_id=1001&sort=price_asc", []string{"Камера A", "Комплект"}, 2},
		{"промежуточная подкатегория", "?category_id=1003", []string{"Комплект"}, 1},
		{"точные категории", "?category_ids=1001,1002,1001", []string{"Книга", "Камера A"}, 2},
		{"точные категории и вторая страница", "?category_ids=1001,1002&limit=1&offset=1", []string{"Камера A"}, 2},
		{"конечная подкатегория", "?category_id=1004", []string{"Комплект"}, 1},
		{"неизвестная категория", "?category_id=9999", []string{}, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/search"+tc.query, nil)
			router.ServeHTTP(w, req)

			require.Equal(t, http.StatusOK, w.Code, w.Body.String())

			var page struct {
				Items []struct{ Title string }
				Total int
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
			require.NotNil(t, page.Items)
			require.Equal(t, tc.total, page.Total)

			titles := make([]string, 0, len(page.Items))
			for _, item := range page.Items {
				titles = append(titles, item.Title)
			}
			require.Equal(t, tc.titles, titles)
		})
	}

	firstPage := httptest.NewRecorder()
	router.ServeHTTP(firstPage, httptest.NewRequest(http.MethodGet, "/api/search?q=камера&category_id=1001&limit=1", nil))
	require.Equal(t, http.StatusOK, firstPage.Code)
	var first struct {
		NextCursor string `json:"next_cursor"`
	}
	require.NoError(t, json.Unmarshal(firstPage.Body.Bytes(), &first))
	require.NotEmpty(t, first.NextCursor)
	require.NotContains(t, firstPage.Body.String(), `"map_point"`)
	secondPage := httptest.NewRecorder()
	path := "/api/search?q=камера&category_id=1001&limit=1&cursor=" + url.QueryEscape(first.NextCursor)
	router.ServeHTTP(secondPage, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusOK, secondPage.Code, secondPage.Body.String())
	require.Contains(t, secondPage.Body.String(), "Камера A")
	require.NotContains(t, secondPage.Body.String(), "Комплект")
	var result struct {
		Items []struct {
			ID       int32           `json:"id"`
			ImageURL string          `json:"image_url"`
			Price    string          `json:"price"`
			Point    json.RawMessage `json:"map_point"`
		}
	}
	require.NoError(t, json.Unmarshal(secondPage.Body.Bytes(), &result))
	require.Len(t, result.Items, 1)
	card := result.Items[0]
	require.Positive(t, card.ID)
	require.Equal(t, "/camera.jpg", card.ImageURL)
	require.Equal(t, "1.00", card.Price)
	require.JSONEq(t, `{"lat":55.83,"lon":37.42,"source":"listing","approximate":true}`, string(card.Point))

	cityPage := httptest.NewRecorder()
	router.ServeHTTP(cityPage, httptest.NewRequest(http.MethodGet, "/api/search?category_id=1002", nil))
	require.Equal(t, http.StatusOK, cityPage.Code)
	require.NoError(t, json.Unmarshal(cityPage.Body.Bytes(), &result))
	require.Len(t, result.Items, 1)
	require.JSONEq(t, `{"lat":55.7558,"lon":37.6173,"source":"city","approximate":true}`, string(result.Items[0].Point))

	for _, query := range []string{"q=%ZZ", "q=%FF", "city=%00", "limit=-1", "has_delivery=maybe", "price_min=3&price_max=1", "sort=unknown", "cursor=invalid"} {
		t.Run("invalid/"+query, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/search?"+query, nil))
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		})
	}

	ctx := t.Context()
	users := NewUserRepository(db)
	buyer, err := users.Create(ctx, "buyer@example.org", "unused", "Buyer", "+79990000002")
	require.NoError(t, err)
	sessions := NewSessionRepository(db)
	const buyerSession = "search-buyer"
	require.NoError(t, sessions.Create(ctx, buyerSession, buyer.ID, time.Now().Add(time.Hour)))
	auth := usecase.NewAuthUsecase(users, sessions, nil, nil)
	search := httptest.NewServer(delivery.NewSearchRouter("", adsv1.NewAdsServiceClient(conn),
		delivery.NewSessionMiddleware(auth), onlineconf.NewSearchCache("")))
	t.Cleanup(search.Close)
	other := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(other.Close)

	gw, err := gateway.New(other.URL, other.URL, search.URL, other.URL, "")
	require.NoError(t, err)

	t.Run("выдача авторизованного покупателя не регистрирует просмотры", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/search?q=камера", nil)
		req.AddCookie(&http.Cookie{Name: "session_id", Value: buyerSession})
		w := httptest.NewRecorder()
		gw.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), "Камера A")

		var count int
		require.NoError(t, db.QueryRowContext(t.Context(), "SELECT count(*) FROM views").Scan(&count))
		require.Zero(t, count)
	})

	t.Run("карта фильтрует до пагинации и не раскрывает точные координаты", func(t *testing.T) {
		const area = "min_lat=55.83&max_lat=55.84&min_lon=37.42&max_lon=37.43"
		const world = "min_lat=-90&max_lat=90&min_lon=-180&max_lon=180"
		var before int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM feed_interest").Scan(&before))
		check := func(query string, total int, titles ...string) {
			t.Helper()
			req := httptest.NewRequest(http.MethodGet, "/api/search/map?"+query, nil)
			req.AddCookie(&http.Cookie{Name: "session_id", Value: buyerSession})
			w := httptest.NewRecorder()
			gw.ServeHTTP(w, req)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var page struct {
				Items []struct {
					Title string
					Point json.RawMessage `json:"map_point"`
				}
				Total int
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
			require.Equal(t, total, page.Total)
			require.NotNil(t, page.Items)
			require.Len(t, page.Items, len(titles))
			for i, title := range titles {
				require.Equal(t, title, page.Items[i].Title)
				require.JSONEq(t, `{"lat":55.83,"lon":37.42,"source":"listing","approximate":true}`, string(page.Items[i].Point))
			}
			require.NotContains(t, w.Body.String(), "55.83234")
			require.NotContains(t, w.Body.String(), "37.41876")
		}
		check(world, 1, "Камера A")
		check(area+"&q=камера&category_id=1001&city=Москва&price_min=1&price_max=1&has_delivery=true", 1, "Камера A")
		check(area+"&q=книга", 0)
		check(area+"&has_delivery=false", 0)
		check(area+"&price_min=2", 0)
		check(area+"&category_ids=1002,1004", 0)
		check("min_lat=55.832&max_lat=55.833&min_lon=37.418&max_lon=37.419", 0)
		check("min_lat=50&max_lat=51&min_lon=37&max_lon=38", 0)
		_, err := db.Exec("UPDATE ad SET latitude=55.831, longitude=37.421 WHERE title='Комплект'")
		require.NoError(t, err)
		check(area+"&q=камера&sort=price_asc&limit=1", 2, "Камера A")
		check(area+"&q=камера&sort=price_asc&limit=1&offset=1", 2, "Комплект")
		check(area+"&q=камера&sort=price_desc", 2, "Комплект", "Камера A")
		var after int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM feed_interest").Scan(&after))
		require.Equal(t, before, after)
	})

	t.Run("без сервиса ads поиск возвращает 503", func(t *testing.T) {
		server.Stop()

		w := httptest.NewRecorder()
		gw.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/search?q=камера", nil))
		require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
		require.JSONEq(t, `{"error":"ads unavailable"}`, w.Body.String())
	})
}
