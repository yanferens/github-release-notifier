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

	EmailsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "github_notifier_emails_total",
		Help: "Delivery attempts by email kind and result",
	}, []string{"kind", "result"})
)
