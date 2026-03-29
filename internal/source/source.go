package source

import (
	"context"
	"time"
)

type Source interface {
	ReadLines(ctx context.Context, tail int, since *time.Duration) ([]string, error)
	Follow(ctx context.Context, lines chan<- string) error
}
