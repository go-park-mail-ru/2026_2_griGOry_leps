package domain

import "time"

const (
	MaxCardEvents = 20
	MaxUTMLength  = 100
)

type CardEvent struct {
	Type      string
	Source    string
	ListingID int32
	At        time.Time
}

// UTM — метки ссылки, по которой пользователь пришёл в текущую сессию; пустое поле — метки нет.
type UTM struct {
	Source   string
	Medium   string
	Campaign string
}

type CardEventBatch struct {
	SessionID string
	Pointer   string
	UTM       UTM
	Events    []CardEvent
}
