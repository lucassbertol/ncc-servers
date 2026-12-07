package notify

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"ncc/internal/telegram"
)

type recorder struct {
	mu     sync.Mutex
	sent   []string
	pauses []time.Duration
	fail   func(text string, attempt int) error
	tries  map[string]int
	done   chan struct{}
	want   int
}

func newQueue(r *recorder, max int) *Queue {
	r.tries = map[string]int{}
	q := New(func(_ context.Context, text string) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.tries[text]++
		if r.fail != nil {
			if err := r.fail(text, r.tries[text]); err != nil {
				return err
			}
		}
		r.sent = append(r.sent, text)
		if len(r.sent) == r.want {
			close(r.done)
		}
		return nil
	}, 3*time.Second, max, func(string, ...any) {})
	q.sleep = func(ctx context.Context, d time.Duration) error {
		r.mu.Lock()
		r.pauses = append(r.pauses, d)
		r.mu.Unlock()
		return ctx.Err()
	}
	return q
}

func runUntil(t *testing.T, q *Queue, r *recorder) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go q.Run(ctx)
	select {
	case <-r.done:
	case <-time.After(5 * time.Second):
		t.Fatalf("sent only %q", r.sent)
	}
}

func TestOneAtATimeInOrderWithGap(t *testing.T) {
	r := &recorder{done: make(chan struct{}), want: 3}
	q := newQueue(r, 10)
	for _, m := range []string{"a", "b", "c"} {
		q.Enqueue(m)
	}
	runUntil(t, q, r)
	if fmt.Sprint(r.sent) != "[a b c]" {
		t.Fatal(r.sent)
	}
	for _, p := range r.pauses[:2] {
		if p != 3*time.Second {
			t.Fatalf("pauses %v", r.pauses)
		}
	}
}

func TestWaitsWhatTelegramAsks(t *testing.T) {
	r := &recorder{done: make(chan struct{}), want: 1}
	r.fail = func(_ string, attempt int) error {
		if attempt <= 2 {
			return &telegram.RetryAfter{Wait: 7 * time.Second}
		}
		return nil
	}
	q := newQueue(r, 10)
	q.Enqueue("a")
	runUntil(t, q, r)
	if r.tries["a"] != 3 || r.pauses[0] != 7*time.Second || r.pauses[1] != 7*time.Second {
		t.Fatal(r.tries, r.pauses)
	}
}

func TestGivesUpAfterFiveAttempts(t *testing.T) {
	r := &recorder{done: make(chan struct{}), want: 1}
	r.fail = func(text string, _ int) error {
		if text == "a" {
			return telegram.ErrUnreachable
		}
		return nil
	}
	q := newQueue(r, 10)
	q.Enqueue("a")
	q.Enqueue("b")
	runUntil(t, q, r)
	if r.tries["a"] != 5 || fmt.Sprint(r.sent) != "[b]" {
		t.Fatal(r.tries, r.sent)
	}
	if r.pauses[0] != 5*time.Second || r.pauses[3] != 40*time.Second {
		t.Fatal("backoff", r.pauses)
	}
}

func TestRejectedMessageIsNotRetried(t *testing.T) {
	r := &recorder{done: make(chan struct{}), want: 1}
	r.fail = func(text string, _ int) error {
		if text == "a" {
			return errors.New("o Telegram recusou: chat not found")
		}
		return nil
	}
	q := newQueue(r, 10)
	q.Enqueue("a")
	q.Enqueue("b")
	runUntil(t, q, r)
	if r.tries["a"] != 1 {
		t.Fatal(r.tries)
	}
}

func TestFullQueueDropsTheOldest(t *testing.T) {
	r := &recorder{done: make(chan struct{}), want: 3}
	q := newQueue(r, 3)
	for _, m := range []string{"1", "2", "3", "4", "5"} {
		q.Enqueue(m)
	}
	if q.Len() != 3 {
		t.Fatal(q.Len())
	}
	runUntil(t, q, r)
	if fmt.Sprint(r.sent) != "[3 4 5]" {
		t.Fatal(r.sent)
	}
}
