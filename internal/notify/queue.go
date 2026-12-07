// Package notify sends messages through the single bot, one at a time.
package notify

import (
	"context"
	"errors"
	"sync"
	"time"

	"ncc/internal/telegram"
)

const attempts = 5

// Queue delivers messages in order, one at a time, with a pause between them,
// so that no message overtakes or replaces another.
type Queue struct {
	send  func(ctx context.Context, text string) error
	gap   time.Duration
	max   int
	logf  func(string, ...any)
	sleep func(ctx context.Context, d time.Duration) error

	mu    sync.Mutex
	items []string
	wake  chan struct{}
}

func New(send func(context.Context, string) error, gap time.Duration, max int, logf func(string, ...any)) *Queue {
	return &Queue{send: send, gap: gap, max: max, logf: logf, sleep: sleep, wake: make(chan struct{}, 1)}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Enqueue adds a message. A full queue drops its oldest message.
func (q *Queue) Enqueue(text string) bool {
	q.mu.Lock()
	if len(q.items) >= q.max {
		q.items = q.items[1:]
		q.logf("fila de avisos cheia: o aviso mais antigo foi descartado")
	}
	q.items = append(q.items, text)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return true
}

func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
}

func (q *Queue) next() (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) == 0 {
		return "", false
	}
	text := q.items[0]
	q.items = q.items[1:]
	return text, true
}

// Run delivers until ctx ends.
func (q *Queue) Run(ctx context.Context) {
	for {
		text, ok := q.next()
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-q.wake:
				continue
			}
		}
		q.deliver(ctx, text)
		if q.sleep(ctx, q.gap) != nil {
			return
		}
	}
}

func (q *Queue) deliver(ctx context.Context, text string) {
	failures := 0
	for waits := 0; waits < 20; {
		err := q.send(ctx, text)
		var wait *telegram.RetryAfter
		switch {
		case err == nil:
			return
		case ctx.Err() != nil:
			return
		case errors.As(err, &wait):
			waits++
			if q.sleep(ctx, wait.Wait) != nil {
				return
			}
		case errors.Is(err, telegram.ErrUnreachable):
			failures++
			if failures >= attempts {
				q.logf("aviso descartado após %d tentativas: %v", attempts, err)
				return
			}
			if q.sleep(ctx, 5*time.Second<<(failures-1)) != nil {
				return
			}
		default:
			q.logf("aviso recusado pelo Telegram: %v", err)
			return
		}
	}
	q.logf("aviso descartado: o Telegram pediu espera muitas vezes")
}
