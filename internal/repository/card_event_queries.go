package repository

const insertCardEventsQuery = `
    INSERT INTO card_event (session_id, pointer, type, source, listing_id, event_at, utm_source, utm_medium, utm_campaign)
    SELECT $1::uuid, $2, e.type, e.source, e.listing_id, e.event_at, NULLIF($7::text, ''), NULLIF($8::text, ''), NULLIF($9::text, '')
    FROM unnest($3::text[], $4::text[], $5::integer[], $6::timestamptz[]) AS e(type, source, listing_id, event_at)
`

const deleteOldCardEventsQuery = `
    DELETE FROM card_event WHERE received_at < $1
`
