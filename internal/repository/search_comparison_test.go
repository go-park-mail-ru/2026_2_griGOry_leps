//go:build searchbench

package repository

import (
	"encoding/csv"
	"encoding/json"
	"net"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/delivery"
	adsv1 "github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gen/ads/v1"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/onlineconf"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/usecase"
)

func experimentServer(t *testing.T, repo usecase.AdRepository) *httptest.Server {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := grpc.NewServer()
	adsv1.RegisterAdsServiceServer(server, delivery.NewAdsGRPCServer(usecase.NewAdUsecase(repo), nil))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	router := delivery.NewSearchRouter("", adsv1.NewAdsServiceClient(conn), nil, onlineconf.NewSearchCache(""))
	httpServer := httptest.NewServer(router)
	t.Cleanup(httpServer.Close)
	return httpServer
}

func TestCatalogSearchBaseline(t *testing.T) {
	db := newTestPool(t)
	for _, path := range []string{"../../db/seed_auth.sql", "../../db/seed_ads.sql"} {
		seed, err := os.ReadFile(path)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), string(seed))
		require.NoError(t, err)
	}
	server := experimentServer(t, NewAdRepository(db))

	file, err := os.Open("../../experiments/search/queries.tsv")
	require.NoError(t, err)
	defer file.Close()

	reader := csv.NewReader(file)
	reader.Comma = '\t'
	reader.FieldsPerRecord = 3
	rows, err := reader.ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 28, "ожидаем заголовок и 27 запросов")

	for _, row := range rows[1:] {
		t.Run(row[1], func(t *testing.T) {
			path := "/api/search?limit=5&q=" + url.QueryEscape(row[1])
			resp, err := server.Client().Get(server.URL + path)
			require.NoError(t, err)
			defer resp.Body.Close()
			require.Equal(t, 200, resp.StatusCode)

			var page struct{ Items []struct{ Title string } }
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&page))
			require.LessOrEqual(t, len(page.Items), 5)

			titles := make([]string, 0, len(page.Items))
			for _, card := range page.Items {
				titles = append(titles, card.Title)
			}
			t.Logf("%s → %q", row[1], titles)
		})
	}
}
