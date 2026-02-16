// Package wait provides retry utilities with exponential backoff.
// This is inspired by frp's backoff implementation.
package wait

import (
	"math/rand/v2"
	"time"
)

// BackoffOptions configures the backoff behavior.
type BackoffOptions struct {
	// Initial duration for first retry.
	Duration time.Duration
	// Multiplier for exponential backoff.
	Factor float64
	// Jitter factor (0.0-1.0) to add randomness.
	Jitter float64
	// Maximum duration cap.
	MaxDuration time.Duration
	// Initial duration when first attempt fails.
	InitDurationIfFail time.Duration

	// FastRetryCount: number of fast retries before using normal backoff.
	FastRetryCount int
	// FastRetryDelay: delay for fast retries.
	FastRetryDelay time.Duration
	// FastRetryJitter: jitter for fast retries.
	FastRetryJitter float64
	// FastRetryWindow: time window for fast retries.
	FastRetryWindow time.Duration
}

// backoffImpl implements exponential backoff with fast retry support.
type backoffImpl struct {
	options BackoffOptions

	lastCalledTime      time.Time
	consecutiveErrCount int

	fastRetryCutoffTime    time.Time
	countInFastRetryWindow int
}

// NewBackoffManager creates a new backoff manager with the given options.
func NewBackoffManager(opts BackoffOptions) *backoffImpl {
	return &backoffImpl{
		options:               opts,
		countInFastRetryWindow: 1,
	}
}

// Backoff returns the next duration to wait.
func (b *backoffImpl) Backoff(previousDuration time.Duration, previousConditionError bool) time.Duration {
	if b.lastCalledTime.IsZero() {
		b.lastCalledTime = time.Now()
		return b.options.Duration
	}
	now := time.Now()
	b.lastCalledTime = now

	if previousConditionError {
		b.consecutiveErrCount++
	} else {
		b.consecutiveErrCount = 0
	}

	// Handle fast retry
	if b.options.FastRetryCount > 0 && previousConditionError {
		b.countInFastRetryWindow++
		if b.countInFastRetryWindow <= b.options.FastRetryCount {
			return Jitter(b.options.FastRetryDelay, b.options.FastRetryJitter)
		}
		if now.After(b.fastRetryCutoffTime) {
			// Reset
			b.fastRetryCutoffTime = now.Add(b.options.FastRetryWindow)
			b.countInFastRetryWindow = 0
		}
	}

	if previousConditionError {
		var duration time.Duration
		if b.consecutiveErrCount == 1 {
			duration = previousDuration
			if duration == 0 {
				duration = b.options.InitDurationIfFail
			}
			if duration == 0 {
				duration = time.Second
			}
		} else {
			duration = previousDuration
			if duration == 0 {
				duration = b.options.Duration
			}
		}

		if b.options.Factor != 0 {
			duration = time.Duration(float64(duration) * b.options.Factor)
		}
		if b.options.Jitter > 0 {
			duration = Jitter(duration, b.options.Jitter)
		}
		if b.options.MaxDuration > 0 && duration > b.options.MaxDuration {
			duration = b.options.MaxDuration
		}
		return duration
	}
	return b.options.Duration
}

// Jitter adds random jitter to a duration.
func Jitter(duration time.Duration, maxFactor float64) time.Duration {
	if maxFactor <= 0 {
		maxFactor = 1.0
	}
	wait := duration + time.Duration(rand.Float64()*maxFactor*float64(duration))
	return wait
}

// BackoffUntil repeatedly calls a function until it returns true or the context is cancelled.
func BackoffUntil(
	fn func() (bool, error),
	backoff *backoffImpl,
	sliding bool,
	stopCh <-chan struct{},
) {
	var delay time.Duration
	previousError := false

	ticker := time.NewTicker(backoff.Backoff(delay, previousError))
	defer ticker.Stop()

	for {
		select {
		case <-stopCh:
			return
		default:
		}

		if !sliding {
			delay = backoff.Backoff(delay, previousError)
		}

		if done, err := fn(); done {
			return
		} else if err != nil {
			previousError = true
		} else {
			previousError = false
		}

		if sliding {
			delay = backoff.Backoff(delay, previousError)
		}

		ticker.Reset(delay)
		select {
		case <-stopCh:
			return
		case <-ticker.C:
		}
	}
}

// DefaultBackoffOptions returns sensible defaults for coordinator reconnection.
func DefaultBackoffOptions() BackoffOptions {
	return BackoffOptions{
		Duration:            time.Second,
		Factor:              2,
		Jitter:              0.1,
		MaxDuration:         30 * time.Second,
		InitDurationIfFail:  time.Second,
		FastRetryCount:      3,
		FastRetryDelay:      200 * time.Millisecond,
		FastRetryJitter:     0.5,
		FastRetryWindow:     time.Minute,
	}
}
