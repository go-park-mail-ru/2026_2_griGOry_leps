package delivery

import (
	"context"
	"errors"
	"log/slog"
	"math"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	adsv1 "github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gen/ads/v1"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/logger"
)

type AdsGRPCServer struct {
	adsv1.UnimplementedAdsServiceServer
	ads     AdUsecase
	sellers SellerUsecase
}

func NewAdsGRPCServer(ads AdUsecase, sellers SellerUsecase) *AdsGRPCServer {
	return &AdsGRPCServer{ads: ads, sellers: sellers}
}

func (s *AdsGRPCServer) SearchPublished(
	ctx context.Context,
	req *adsv1.SearchRequest,
) (*adsv1.SearchPage, error) {
	if ids := metadata.ValueFromIncomingContext(ctx, "x-request-id"); len(ids) == 1 {
		ctx = logger.WithRequestID(ctx, logger.NormalizeRequestID(ids[0]))
	}

	if req == nil || req.Limit < 0 || req.Offset < 0 ||
		req.Limit > math.MaxInt || req.Offset > math.MaxInt {
		return nil, status.Error(codes.InvalidArgument, "invalid pagination")
	}
	if req.CategoryId < 0 || !validAdListText(req.Query) || !validAdListText(req.City) {
		return nil, status.Error(codes.InvalidArgument, "invalid search parameters")
	}

	if req.CategoryId != 0 && len(req.CategoryIds) > 0 {
		return nil, status.Error(codes.InvalidArgument, "use either category_id or category_ids")
	}
	for _, id := range req.CategoryIds {
		if id <= 0 {
			return nil, status.Error(codes.InvalidArgument, "invalid category_ids")
		}
	}

	if req.UserId < 0 || (req.VisitorId != "" &&
		(req.UserId != 0 || !visitorIDPattern.MatchString(req.VisitorId))) {
		return nil, status.Error(codes.InvalidArgument, "invalid viewer")
	}

	var bounds *domain.MapBounds
	if b := req.Bounds; b != nil {
		bounds = &domain.MapBounds{MinLat: b.MinLat, MaxLat: b.MaxLat, MinLon: b.MinLon, MaxLon: b.MaxLon}
		if !bounds.Valid() {
			return nil, status.Error(codes.InvalidArgument, "invalid map bounds")
		}
	}

	page, err := s.ads.List(ctx, domain.ListAdsParams{
		Bounds: bounds,
		Viewer: domain.Viewer{
			UserID:    req.UserId,
			VisitorID: req.VisitorId,
		},
		Query:       req.Query,
		CategoryID:  req.CategoryId,
		CategoryIDs: req.CategoryIds,
		City:        req.City,
		PriceMin:    req.PriceMin,
		PriceMax:    req.PriceMax,
		HasDelivery: req.HasDelivery,
		Sort:        req.Sort,
		Limit:       int(req.Limit),
		Offset:      int(req.Offset),
		Cursor:      req.Cursor,
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, status.FromContextError(err).Err()
		}
		if invalidAdListParams(err) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}

		slog.ErrorContext(ctx, "search published ads", "err", err)
		return nil, status.Error(codes.Internal, "search failed")
	}

	result := &adsv1.SearchPage{
		Total:      int64(page.Total),
		Limit:      int64(page.Limit),
		Offset:     int64(page.Offset),
		NextCursor: page.NextCursor,
	}

	for _, ad := range page.Items {
		result.Items = append(result.Items, &adsv1.SearchCard{
			Id:                  ad.ID,
			Title:               ad.Title,
			PriceKopecks:        ad.Price,
			IsFree:              ad.IsFree,
			ImageUrl:            ad.ImageURL,
			City:                ad.City,
			HasDelivery:         ad.HasDelivery,
			CategoryId:          ad.CategoryID,
			PublishedUnixMicros: ad.CreatedAt.UnixMicro(),
			Latitude:            ad.Location.Lat,
			Longitude:           ad.Location.Lon,
		})
	}

	return result, nil
}

func (s *AdsGRPCServer) GetSellerStats(ctx context.Context, req *adsv1.SellerStatsRequest) (*adsv1.SellerStats, error) {
	if ids := metadata.ValueFromIncomingContext(ctx, "x-request-id"); len(ids) == 1 {
		ctx = logger.WithRequestID(ctx, logger.NormalizeRequestID(ids[0]))
	}
	if req.GetUserId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}
	stats, err := s.sellers.Stats(ctx, req.GetUserId())
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, status.FromContextError(err).Err()
		}
		slog.ErrorContext(ctx, "get seller stats", "err", err)
		return nil, status.Error(codes.Internal, "internal error")
	}
	return &adsv1.SellerStats{Rating: stats.Rating, ReviewsCount: int64(stats.ReviewsCount)}, nil
}
