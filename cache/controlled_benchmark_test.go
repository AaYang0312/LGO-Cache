package cache

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestControlledColdBurst(t *testing.T) {
	if os.Getenv("LGO_RUN_BENCH") != "1" {
		t.Skip("opt-in isolated mock benchmark")
	}
	previous := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(previous)
	payload := bytes.Repeat([]byte("x"), 1024)
	type result struct {
		Round       int
		Mode        string
		Requests    int
		SourceCalls int64
		Errors      int64
		ElapsedMS   float64
		P50MS       float64
		P95MS       float64
		P99MS       float64
	}
	for round := 0; round < 10; round++ {
		modes := []string{"direct", "cache"}
		if round%2 == 1 {
			modes = []string{"cache", "direct"}
		}
		for _, mode := range modes {
			var calls, failures atomic.Int64
			pool := make(chan struct{}, 4)
			getter := GetterFunc(func(string) ([]byte, error) {
				pool <- struct{}{}
				defer func() { <-pool }()
				calls.Add(1)
				time.Sleep(10 * time.Millisecond)
				return payload, nil
			})
			g := NewGroup(fmt.Sprintf("controlled-%d-%s", round, mode), 1<<20, getter)
			durations := make([]float64, 100)
			start := make(chan struct{})
			var ready, wg sync.WaitGroup
			ready.Add(100)
			wg.Add(100)
			for i := range durations {
				go func(i int) {
					defer wg.Done()
					ready.Done()
					<-start
					began := time.Now()
					var b []byte
					var err error
					if mode == "direct" {
						b, err = getter.Get("key")
					} else {
						var v ByteView
						v, err = g.Get("key")
						b = v.ByteSlice()
					}
					durations[i] = float64(time.Since(began).Nanoseconds()) / 1e6
					if err != nil || !bytes.Equal(b, payload) {
						failures.Add(1)
					}
				}(i)
			}
			ready.Wait()
			began := time.Now()
			close(start)
			wg.Wait()
			elapsed := float64(time.Since(began).Nanoseconds()) / 1e6
			sort.Float64s(durations)
			r := result{round, mode, 100, calls.Load(), failures.Load(), elapsed, durations[49], durations[94], durations[98]}
			encoded, _ := json.Marshal(r)
			fmt.Println(string(encoded))
			want := int64(100)
			if mode == "cache" {
				want = 1
			}
			if calls.Load() != want || failures.Load() != 0 {
				t.Fatalf("invalid run: %s", encoded)
			}
			mu.Lock()
			delete(groups, g.name)
			mu.Unlock()
		}
	}
}
