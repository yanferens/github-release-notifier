package service

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	SubscriptionsTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "github_notifier_subscriptions_total",
		Help: "The total number of processed subscriptions",
	})
)
