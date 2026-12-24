package services

import (
	"context"
)

type EventPublisher interface {
	Publish(ctx context.Context, event Event) error
}

type Event struct {
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       any
}
