EXPLAIN (ANALYZE, BUFFERS)
SELECT status,count(*) FROM ad WHERE user_id=42 GROUP BY status;

PREPARE mine AS
SELECT a.id,a.user_id,COALESCE(a.category_id,0),a.title,
       COALESCE(a.description,''),a.price,COALESCE(a.city,''),a.has_delivery,
       a.is_free,COALESCE(image.url,''),a.status,COALESCE(a.close_reason,''),
       COALESCE(a.published_at,a.created_at),a.updated_at,COALESCE(a.rejection_reason,''),
       (SELECT COUNT(*) FROM views WHERE ad_id=a.id AND is_first)
FROM ad a
LEFT JOIN LATERAL (
    SELECT url FROM ad_image WHERE ad_id=a.id ORDER BY position,image_id LIMIT 1
) image ON true
WHERE a.user_id=$1 AND ($2::text='' OR a.status=$2)
ORDER BY a.updated_at DESC,a.id DESC LIMIT $3 OFFSET $4;

EXPLAIN (ANALYZE, BUFFERS) EXECUTE mine(42,'',20,0);
EXPLAIN (ANALYZE, BUFFERS) EXECUTE mine(42,'moderation',20,0);
SELECT indexrelname, pg_relation_size(indexrelid) FROM pg_stat_user_indexes
WHERE indexrelname IN ('ad_user_updated_idx','bench_user_status_updated');
