package jobs

import (
	"context"

	"go.laravel.com/queue"

	"app/delivery"
)

var All = []any{
	DeliverNotification{},
}

// DeliverNotification sends one notification delivery, with retries.
type DeliverNotification struct {
	DeliveryID int64 `json:"delivery_id"`
}

func (j DeliverNotification) Handle(ctx context.Context) error {
	return delivery.Send(ctx, j.DeliveryID)
}

func (DeliverNotification) JobOptions() queue.Options {
	return queue.Options{Queue: "notifications", Tries: delivery.Tries, Backoff: delivery.Backoff}
}
