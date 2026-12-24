package artifacthub

import (
	"net/http"
	"testing"
	"time"
)

func TestRateLimitBackoffIsLongerThanServerErrorBackoff(t *testing.T) {
	const retryDelay = 10 * time.Millisecond
	for name, tc := range map[string]struct {
		status int
		min    time.Duration
		max    time.Duration
	}{
		"429": {http.StatusTooManyRequests, retryDelay * rateLimitFactor, time.Hour},
		"502": {http.StatusBadGateway, retryDelay, retryDelay * rateLimitFactor},
	} {
		t.Run(name, func(t *testing.T) {
			var calls int
			c, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				if calls == 1 {
					w.WriteHeader(tc.status)
					return
				}
				_, _ = w.Write([]byte(`{}`))
			}, func(cfg *Config) { cfg.RetryDelay = retryDelay })

			start := time.Now()
			if _, err := c.GetHubStats(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := time.Since(start); got < tc.min || got >= tc.max {
				t.Errorf("waited %s, want within [%s, %s)", got, tc.min, tc.max)
			}
		})
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Now().UTC()
	for name, tc := range map[string]struct {
		value string
		want  time.Duration
		min   time.Duration
		max   time.Duration
	}{
		"empty":          {value: "", want: 0},
		"zero":           {value: "0", want: 0},
		"negative":       {value: "-5", want: 0},
		"seconds":        {value: " 12 ", want: 12 * time.Second},
		"capped":         {value: "120", want: maxRetryAfter},
		"duration ovf":   {value: "9223372037", want: maxRetryAfter},
		"int64 overflow": {value: "99999999999999999999999999", want: maxRetryAfter},
		"neg overflow":   {value: "-99999999999999999999999999", want: 0},
		"invalid":        {value: "later", want: 0},
		"past date":      {value: now.Add(-10 * time.Second).Format(http.TimeFormat), want: 0},
		"far future":     {value: now.Add(10 * time.Minute).Format(http.TimeFormat), want: maxRetryAfter},
		"near future":    {value: now.Add(5 * time.Second).Format(http.TimeFormat), min: 3 * time.Second, max: 6 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			h := http.Header{}
			if tc.value != "" {
				h.Set("Retry-After", tc.value)
			}
			got := retryAfter(h)
			if tc.max > 0 {
				if got < tc.min || got > tc.max {
					t.Errorf("retryAfter(%q) = %s, want within [%s, %s]", tc.value, got, tc.min, tc.max)
				}
				return
			}
			if got != tc.want {
				t.Errorf("retryAfter(%q) = %s, want %s", tc.value, got, tc.want)
			}
		})
	}
}
