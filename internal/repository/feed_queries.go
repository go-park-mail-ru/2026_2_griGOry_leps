package repository

const recordSearchQuery = `
 INSERT INTO feed_interest (viewer,query,category_id)
 VALUES ($1,$2,NULLIF($3::integer,0))
`

const recordOpenQuery = `
 INSERT INTO feed_interest (viewer,ad_id,category_id)
 SELECT $1,id,category_id
 FROM ad WHERE id=$2 AND status='active'
`

const listFeedQuery = `
 WITH recent AS (
  SELECT query, ad_id, category_id,
         round(1000 * power(0.5::float8,
         extract(epoch FROM ($2::timestamptz-occurred_at))/604800.0))::int AS weight
  FROM feed_interest
  WHERE viewer=$1
    AND occurred_at <= $2
    AND occurred_at > $2 - interval '30 days'
  ORDER BY occurred_at DESC, id DESC
  LIMIT 50
 ), terms AS MATERIALIZED (
  SELECT query, sum(weight) AS weight
  FROM recent
  WHERE query IS NOT NULL
  GROUP BY query
 ), opened AS (
  SELECT ad_id, sum(weight) AS weight
  FROM recent
  WHERE ad_id IS NOT NULL
  GROUP BY ad_id
 ), categories AS (
  SELECT category_id, sum(weight) AS weight
  FROM recent
  WHERE category_id IS NOT NULL
  GROUP BY category_id
 ), links(src,dst) AS (VALUES
  ('home-appliances','home-kitchen'),
  ('sport-bikes','sport-scooters'),
  ('electronics-phones','electronics-audio-video'),
  ('electronics-laptops','electronics-gaming'),
  ('kids-strollers','kids-car-seats'),
  ('auto-cars','parts-cars'),
  ('pets-dogs','pets-supplies'),
  ('pets-cats','pets-supplies')
 ), related AS (
  SELECT target.category_id, sum(c.weight) AS weight
  FROM categories c
  JOIN category source USING (category_id)
  JOIN links l ON source.slug IN (l.src,l.dst)
  JOIN category target ON target.slug =
    CASE WHEN source.slug=l.src THEN l.dst ELSE l.src END
  GROUP BY target.category_id
 ), ranked AS (
  SELECT a.id, COALESCE(a.published_at,a.created_at) AS published,
    EXISTS (
      SELECT 1 FROM listing_promotion lp
      WHERE lp.ad_id=a.id AND lp.paid_at <= $2 AND lp.expires_at > $2
        AND (lp.cancelled_at IS NULL OR lp.cancelled_at > $2)
    ) AS promoted,
    (5 * COALESCE((
       SELECT sum(t.weight)
       FROM terms t
       WHERE strpos(lower(a.title),t.query)>0
     ),0)
     + 3 * COALESCE(o.weight,0)
     + 2 * COALESCE(c.weight,0)
     + COALESCE(r.weight,0))::bigint AS score
  FROM ad a
  LEFT JOIN categories c ON a.category_id=c.category_id
  LEFT JOIN related r ON a.category_id=r.category_id
  LEFT JOIN opened o ON a.id=o.ad_id
  WHERE a.status='active'
 ), page AS (
  SELECT * FROM ranked
  WHERE $3::timestamptz IS NULL
     OR (promoted,score,published,id) < ($8::boolean,$5::bigint,$3,$4::integer)
  ORDER BY promoted DESC,score DESC,published DESC,id DESC
  LIMIT $6 OFFSET $7
 )
 SELECT ` + adCardColumns + `, p.score, p.promoted, a.latitude, a.longitude
 FROM page p JOIN ad a ON a.id=p.id
 ` + adMainImageJoin + `
 ORDER BY p.promoted DESC,p.score DESC,p.published DESC,p.id DESC
`
