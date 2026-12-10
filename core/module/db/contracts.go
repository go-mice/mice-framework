package db

import "context"

type DBHealth interface {
	PingContext(ctx context.Context) error
}
