package providers

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var spacing = map[string]time.Duration{
	"tmdb":        125 * time.Millisecond,
	"openlibrary": 350 * time.Millisecond,
	"igdb":        260 * time.Millisecond,
}

func (r *Registry) reserve(ctx context.Context, p string) error {
	step := spacing[p]
	deadline, ok := ctx.Deadline()
	if !ok {
		return ErrUnavailable
	}
	for time.Now().Before(deadline) {
		var delay time.Duration
		if r.db != nil {
			// Claim a slot only when it is ready. A waiter rechecks the schedule
			// after waking so an intervening Retry-After also applies to it.
			var granted bool
			err := r.db.QueryRow(ctx, `INSERT INTO provider_budgets (provider,next_at)
   VALUES ($1,clock_timestamp()+$2 * interval '1 microsecond')
   ON CONFLICT(provider) DO UPDATE SET next_at=clock_timestamp()+$2 * interval '1 microsecond'
   WHERE provider_budgets.next_at <= clock_timestamp() RETURNING true`,
				p, float64(step.Microseconds())).Scan(&granted)
			if err == nil {
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return ErrUnavailable
			}
			var micros int64
			if err := r.db.QueryRow(ctx, `SELECT greatest(0,extract(epoch from(next_at-clock_timestamp()))*1000000)::bigint FROM provider_budgets WHERE provider=$1`, p).Scan(&micros); err != nil {
				return ErrUnavailable
			}
			delay = time.Duration(micros) * time.Microsecond
		} else {
			r.mu.Lock()
			now := time.Now()
			delay = r.next[p].Sub(now)
			if delay <= 0 {
				r.next[p] = now.Add(step)
				r.mu.Unlock()
				return nil
			}
			r.mu.Unlock()
		}
		if delay > time.Until(deadline) {
			return ErrUnavailable
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ErrUnavailable
		case <-timer.C:
		}
	}
	return ErrUnavailable
}

func (r *Registry) backoff(ctx context.Context, p, header string) {
	wait := time.Second
	if seconds, err := strconv.ParseInt(strings.TrimSpace(header), 10, 32); err == nil && seconds >= 0 {
		wait = time.Duration(seconds) * time.Second
	} else if date, err := http.ParseTime(header); err == nil && date.After(time.Now()) {
		wait = time.Until(date)
	}
	if r.db != nil {
		_, _ = r.db.Exec(ctx, `INSERT INTO provider_budgets(provider,next_at) VALUES($1,clock_timestamp()+$2 * interval '1 microsecond')
   ON CONFLICT(provider) DO UPDATE SET next_at=greatest(provider_budgets.next_at,excluded.next_at)`, p, float64(wait.Microseconds()))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	until := time.Now().Add(wait)
	if until.After(r.next[p]) {
		r.next[p] = until
	}
}
