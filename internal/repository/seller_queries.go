package repository

const sellerStatsJoin = `
 LEFT JOIN LATERAL (
  SELECT ROUND(AVG(rv.rating), 2)::float8 AS rating, COUNT(*) AS reviews_count
  FROM review rv
  WHERE rv.seller_id = u.user_id
 ) stats ON true
`

const getSellerQuery = `
 SELECT COALESCE(stats.rating,0), COALESCE(stats.reviews_count,0),
 (SELECT count(*) FROM ad WHERE user_id=u.user_id AND status='sold'),
 (SELECT count(*) FROM ad WHERE user_id=u.user_id AND status='active')
 FROM (SELECT $1::integer AS user_id) u
` + sellerStatsJoin + `
`

const sellerAdFilter = `
 WHERE a.user_id=$1 AND a.status='active'
 AND ($2::integer=0 OR a.category_id=$2)
`

const countSellerAdsQuery = `SELECT count(*) FROM ad a` + sellerAdFilter

const listSellerAdsQuery = `
 SELECT ` + adCardColumns + `
 FROM ad a
` + adMainImageJoin + sellerAdFilter + `
 ORDER BY
 CASE WHEN $3::text='price_asc' THEN a.price END ASC,
 CASE WHEN $3::text='price_desc' THEN a.price END DESC,
 CASE WHEN $3::text='newest' THEN COALESCE(a.published_at,a.created_at) END DESC,
 a.id DESC
 LIMIT $4 OFFSET $5
`

const listSellerCategoriesQuery = `
 SELECT c.category_id, c.name, count(*)
 FROM ad a
 JOIN category c ON c.category_id=a.category_id
 WHERE a.user_id=$1 AND a.status='active'
 GROUP BY c.category_id, c.name
 ORDER BY count(*) DESC, c.name
`

const sellerReviewFilter = `
 FROM review rv
 WHERE rv.seller_id=$1
 AND (NOT $2::boolean OR EXISTS (SELECT 1 FROM review_image ri WHERE ri.rew_id=rv.rew_id))
`

const countSellerReviewsQuery = `SELECT count(*)` + sellerReviewFilter

const listSellerReviewsQuery = `
 SELECT rv.rew_id, rv.user_id,
 rv.rating::float8, COALESCE(rv.text,''), COALESCE(rv.listing_title,''), rv.created_at,
 COALESCE((SELECT array_agg(ri.url ORDER BY ri.position, ri.image_id)
           FROM review_image ri WHERE ri.rew_id=rv.rew_id), '{}'::text[])
 FROM review rv
 WHERE rv.seller_id=$1
 AND (NOT $2::boolean OR EXISTS (SELECT 1 FROM review_image ri WHERE ri.rew_id=rv.rew_id))
 ORDER BY
 CASE WHEN $3::text='rating_desc' THEN rv.rating END DESC,
 CASE WHEN $3::text='rating_asc' THEN rv.rating END ASC,
 rv.created_at DESC,
 rv.rew_id DESC
 LIMIT $4 OFFSET $5
`

const sellerStatsQuery = `
 SELECT COALESCE(ROUND(AVG(rv.rating), 2)::float8, 0), count(*)
 FROM review rv
 WHERE rv.seller_id=$1
`

const sellerRatingQuery = `
 SELECT COALESCE(ROUND(AVG(rv.rating), 2)::float8, 0)
 FROM review rv
 WHERE rv.seller_id=$1
`

const sellerRatingDistributionQuery = `
 SELECT ROUND(rv.rating)::int AS stars, count(*)
 FROM review rv
 WHERE rv.seller_id=$1
 GROUP BY stars
`

const reviewedOrderListingsQuery = `
    SELECT r.ad_id
    FROM orders o
    LEFT JOIN order_item i ON i.order_id = o.id
    LEFT JOIN review r ON r.ad_id = i.ad_id AND r.user_id = o.buyer_id
    WHERE o.id = $1 AND o.buyer_id = $2
    ORDER BY r.ad_id
`

const createOrderReviewQuery = `
    WITH eligible AS (
        SELECT o.buyer_id, i.ad_id, i.seller_id, i.title
        FROM orders o
        JOIN order_item i ON i.order_id = o.id
        JOIN ad a ON a.id = i.ad_id AND a.user_id = i.seller_id
        WHERE o.id = $1 AND o.buyer_id = $2 AND i.ad_id = $3
          AND o.status = 'placed' AND o.payment_status = 'paid'
          AND o.buyer_id <> i.seller_id
    ), created AS (
        INSERT INTO review (user_id, ad_id, seller_id, listing_title, rating, text)
        SELECT buyer_id, ad_id, seller_id, title, $4, $5 FROM eligible
        ON CONFLICT (user_id, ad_id) DO NOTHING
        RETURNING rew_id
    )
    SELECT EXISTS (SELECT 1 FROM eligible), EXISTS (SELECT 1 FROM created)
`

const createSellerReportQuery = `
 INSERT INTO seller_report (seller_id, reporter_id, reason, comment)
 VALUES ($1, $2, $3, $4)
`
