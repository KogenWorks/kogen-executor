package executor

import (
	"context"
	"time"
)

const StoppedCommandLimit = 2 * time.Minute

type StoppedCommandClock interface {
	NewTicker(d time.Duration) (<-chan time.Time, func())
}

type stoppedCommandClockKey struct{}

func WithStoppedCommandClock(ctx context.Context, c StoppedCommandClock) context.Context {
	return context.WithValue(ctx, stoppedCommandClockKey{}, c)
}

func StoppedCommandClockFromContext(ctx context.Context) StoppedCommandClock {
	if c, ok := ctx.Value(stoppedCommandClockKey{}).(StoppedCommandClock); ok && c != nil {
		return c
	}
	return realStoppedCommandClock{}
}

type realStoppedCommandClock struct{}

func (realStoppedCommandClock) NewTicker(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTicker(d)
	return t.C, t.Stop
}
