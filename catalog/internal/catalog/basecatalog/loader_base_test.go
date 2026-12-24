package basecatalog

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestWaitForInflightWrites(t *testing.T) {
	tests := []struct {
		name   string
		writes []time.Duration // how long each write lasts
		want   time.Duration
	}{
		{name: "no write", want: 0},
		{name: "one write", writes: []time.Duration{2 * time.Second}, want: 2 * time.Second},
		{name: "overlapping writes", writes: []time.Duration{3 * time.Second, time.Second}, want: 3 * time.Second},
		{name: "timeout", writes: []time.Duration{time.Minute}, want: 30 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				loader := NewBaseLoader(nil)
				for _, duration := range tt.writes {
					loader.TrackWrite()
					time.AfterFunc(duration, loader.WriteComplete)
				}

				start := time.Now()
				loader.WaitForInflightWrites(30 * time.Second)
				assert.Equal(t, tt.want, time.Since(start))
				time.Sleep(time.Minute)
			})
		})
	}
}

// TestWaitForInflightWrites_BetweenWrites waits while another goroutine writes one record after the
// other, as a reload does during a sync.
func TestWaitForInflightWrites_BetweenWrites(t *testing.T) {
	loader := NewBaseLoader(nil)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				loader.TrackWrite()
				loader.WriteComplete()
			}
		}
	}()

	for range 10_000 {
		loader.WaitForInflightWrites(time.Second)
	}
	close(stop)
	<-stopped
}
