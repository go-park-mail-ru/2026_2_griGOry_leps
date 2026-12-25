package repository

const getListingQuery = `
    SELECT (SELECT COUNT(*) FROM views WHERE ad_id = a.id AND is_first),
           CASE WHEN a.user_id = $2 THEN (
               SELECT COALESCE(jsonb_agg(to_jsonb(d) ORDER BY d.date), '[]'::jsonb)
               FROM (
                   SELECT (view_at AT TIME ZONE 'Europe/Moscow')::date AS date, COUNT(*) AS count
                   FROM views WHERE ad_id = a.id AND is_first
                     AND (view_at AT TIME ZONE 'Europe/Moscow')::date BETWEEN
                          (now() AT TIME ZONE 'Europe/Moscow')::date - 29 AND (now() AT TIME ZONE 'Europe/Moscow')::date
                   GROUP BY 1
               ) d
           ) ELSE '[]'::jsonb END,
           CASE WHEN a.user_id = $2 THEN (SELECT count(*) FROM favorites f WHERE f.ad_id = a.id AND f.user_id <> a.user_id) ELSE 0 END,
           CASE WHEN a.user_id = $2 THEN (
               SELECT count(DISTINCT c.buyer_id) FROM conversation c
               WHERE c.ad_id = a.id AND c.buyer_id <> a.user_id
                 AND EXISTS (SELECT 1 FROM message m WHERE m.room_id = c.room_id AND m.sender_id = c.buyer_id)
           ) ELSE 0 END,
           CASE WHEN a.user_id = $2 THEN (
               SELECT count(*) FROM cart_item ci JOIN cart ct ON ct.id = ci.cart_id
               WHERE ci.ad_id = a.id AND ct.user_id <> a.user_id
           ) ELSE 0 END,
           CASE WHEN a.user_id = $2 THEN (
               SELECT max(expires_at) FROM listing_promotion
               WHERE ad_id = a.id AND cancelled_at IS NULL AND expires_at > statement_timestamp()
           ) END,
           a.id, a.user_id, a.category_id, COALESCE(c.name, ''), COALESCE(cp.path, ''),
           a.title, COALESCE(a.description, ''), a.price, a.is_free, a.is_negotiable, a.condition,
           COALESCE(a.city, ''), a.address, a.latitude, a.longitude, a.has_delivery, a.status, a.close_reason, a.rejection_reason,
           a.published_at, a.created_at, a.updated_at,
           COALESCE(r.rating, 0), COALESCE(r.reviews_count, 0),
           EXISTS (
               SELECT 1
               FROM cart_item ci
               JOIN cart ct ON ct.id = ci.cart_id
               WHERE ct.user_id = $2 AND ci.ad_id = a.id
           ),
           COALESCE((
               SELECT jsonb_agg(jsonb_build_object('ID', image_id, 'URL', url) ORDER BY position, image_id)
               FROM ad_image
               WHERE ad_id = a.id
           ), '[]'::jsonb),
           COALESCE((
               WITH prices AS (
                   SELECT prh_id, price, changed_at,
                          lead(changed_at, 1, 'infinity') OVER (ORDER BY changed_at, prh_id) AS until_at
                   FROM price_history WHERE ad_id = a.id
               ), statuses AS (
                   SELECT status, changed_at,
                          lead(changed_at, 1, 'infinity') OVER (ORDER BY changed_at, stat_id) AS until_at
                   FROM ad_status_event WHERE ad_id = a.id AND a.user_id <> $2
               ), visible AS (
                   SELECT prh_id, price, changed_at FROM prices WHERE a.user_id = $2
                   UNION ALL
                   -- Show each price when it first became visible, even if set in a draft.
                   SELECT p.prh_id, p.price, min(greatest(p.changed_at, s.changed_at))
                   FROM prices p JOIN statuses s
                     ON greatest(p.changed_at, s.changed_at) < least(p.until_at, s.until_at)
                   WHERE s.status = 'active'
                   GROUP BY p.prh_id, p.price
               ), history AS (
                   SELECT *, lag(price) OVER (ORDER BY changed_at, prh_id) AS previous_price
                   FROM visible
               )
               SELECT jsonb_agg(
                   jsonb_build_object(
                       'price', h.price,
                       'changed_at', h.changed_at
                   )
                   ORDER BY h.changed_at, h.prh_id
               )
               FROM history h
               WHERE a.user_id = $2 OR h.price IS DISTINCT FROM h.previous_price
           ), '[]'::jsonb)
    FROM ad a
    LEFT JOIN category c ON c.category_id = a.category_id
    LEFT JOIN LATERAL (
        WITH RECURSIVE chain AS (
            SELECT category_id, parent_id, name, 0 AS depth
            FROM category
            WHERE category_id = a.category_id
            UNION ALL
            SELECT p.category_id, p.parent_id, p.name, chain.depth + 1
            FROM category p
            JOIN chain ON p.category_id = chain.parent_id
            WHERE chain.depth < 10
        )
        SELECT string_agg(name, ' › ' ORDER BY depth DESC) AS path FROM chain
    ) cp ON true
    LEFT JOIN LATERAL (
        SELECT ROUND(AVG(rv.rating), 2)::float8 AS rating, COUNT(*) AS reviews_count
        FROM review rv
        WHERE rv.seller_id = a.user_id
    ) r ON true
    WHERE a.id = $1
`

const listingPhotosQuery = `
    SELECT image_id, url
    FROM ad_image
    WHERE ad_id = $1
    ORDER BY position, image_id
`

const getListingStateForUpdateQuery = `
    SELECT user_id, status, category_id, title, COALESCE(description, ''), price,
           is_free, is_negotiable, condition, address, has_delivery, latitude, longitude
    FROM ad
    WHERE id = $1
    FOR UPDATE
`

const createListingQuery = `
    INSERT INTO ad (user_id, status, category_id, title, description, price,
                    is_free, is_negotiable, condition, address, has_delivery, city, latitude, longitude)
    VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $10, $11, NULLIF($12, ''), $13, $14)
    RETURNING id
`

const updateListingQuery = `
    UPDATE ad
    SET status = $2, category_id = $3, title = $4, description = NULLIF($5, ''), price = $6,
        is_free = $7, is_negotiable = $8, condition = $9, address = $10, has_delivery = $11,
        latitude = $12, longitude = $13,
        published_at = CASE WHEN status = 'closed' THEN NULL ELSE published_at END
    WHERE id = $1
`

const lockOwnPhotosQuery = `
    SELECT image_id
    FROM ad_image
    WHERE image_id = ANY($1) AND user_id = $2 AND (ad_id IS NULL OR ad_id = $3)
    FOR UPDATE
`

const detachMissingPhotosQuery = `
    DELETE FROM ad_image
    WHERE ad_id = $1 AND NOT (image_id = ANY($2))
    RETURNING url
`

const shiftPhotoPositionsQuery = `
    UPDATE ad_image
    SET position = position + 10000
    WHERE ad_id = $1
`

const attachPhotosQuery = `
    UPDATE ad_image i
    SET ad_id = $1, position = t.ord - 1
    FROM unnest($2::integer[]) WITH ORDINALITY AS t(id, ord)
    WHERE i.image_id = t.id
`

const deleteListingPhotosQuery = `
    SELECT url
    FROM ad_image
    WHERE ad_id = $1
`

const deleteListingQuery = `
    DELETE FROM ad
    WHERE id = $1
`

const closeListingQuery = `
    UPDATE ad
    SET status = 'closed', close_reason = $2,
        published_at = CASE WHEN status = 'moderation' THEN NULL ELSE published_at END
    WHERE id = $1
`

const isLeafCategoryQuery = `
    SELECT EXISTS (
        SELECT 1
        FROM category c
        WHERE c.category_id = $1
          AND NOT EXISTS (SELECT 1 FROM category ch WHERE ch.parent_id = c.category_id)
    )
`

const categoryAllowsDeliveryQuery = `
    SELECT delivery_allowed FROM category WHERE category_id = $1
`

const listCategoriesQuery = `
    SELECT category_id, parent_id, name, slug, delivery_allowed
    FROM category
    ORDER BY category_id
`

const createPhotoQuery = `
    INSERT INTO ad_image (user_id, url)
    VALUES ($1, $2)
    RETURNING image_id
`

const deleteStalePhotosQuery = `
    DELETE FROM ad_image
    WHERE ad_id IS NULL AND created_at < $1
    RETURNING url
`

const recordUserViewQuery = `
    INSERT INTO views (ad_id, user_id, is_first) VALUES ($1, $2, true)
    ON CONFLICT (ad_id, user_id) WHERE is_first DO NOTHING
`

const recordGuestViewQuery = `
    INSERT INTO views (ad_id, visitor_id, is_first) VALUES ($1, $2::uuid, true)
    ON CONFLICT (ad_id, visitor_id) WHERE is_first DO NOTHING
`

const countListingViewsQuery = `
    SELECT COUNT(*) FROM views WHERE ad_id = $1 AND is_first
`
const updateListingStatusAndPriceQuery = `
    UPDATE ad SET status = $2, price = $3 WHERE id = $1
`

const getListingPublishedAtQuery = `
    SELECT changed_at FROM ad_status_event WHERE ad_id = $1 AND status = 'active'
`
