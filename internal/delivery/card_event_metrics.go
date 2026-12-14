package delivery

import "github.com/prometheus/client_golang/prometheus"

var cardEventsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "goget_card_events_total",
	Help: "Listing card events by type, feed source, and pointer kind.",
}, []string{"type", "source", "pointer"})

func init() {
	prometheus.MustRegister(cardEventsTotal)
}
