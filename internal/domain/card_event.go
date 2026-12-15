package domain

import "time"

const MaxCardEvents = 20

type CardEvent struct {
	Type      string
	Source    string
	ListingID int32
	At        time.Time
}

type CardEventBatch struct {
	SessionID string
	Pointer   string
	Events    []CardEvent
}
