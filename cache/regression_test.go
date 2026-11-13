package cache

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoadRechecksCacheAfterEarlierMiss(t *testing.T) {
	var calls atomic.Int64
	g := NewGroup(t.Name(), 1024, GetterFunc(func(string) ([]byte, error) {
		calls.Add(1)
		return nil, errors.New("unexpected source call after cache filled")
	}))
	// Deterministic interleaving: caller A misses, B fills, then A enters Load.
	if _, ok := g.mainCache.Get("k"); ok {
		t.Fatal("expected initial miss")
	}
	g.PopulateCache("k", ByteView{b: []byte("filled")})
	v, err := g.Load("k")
	if err != nil || v.String() != "filled" || calls.Load() != 0 {
		t.Fatalf("value=%q err=%v calls=%d", v.String(), err, calls.Load())
	}
}
func TestConcurrentColdBurst(t *testing.T) {
	var calls atomic.Int64
	g := NewGroup(t.Name(), 4096, GetterFunc(func(string) ([]byte, error) {
		calls.Add(1)
		time.Sleep(10 * time.Millisecond)
		return []byte("value"), nil
	}))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			v, e := g.Get("k")
			if e != nil || v.String() != "value" {
				t.Errorf("value=%q err=%v", v.String(), e)
			}
		}()
	}
	close(start)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("source calls=%d want 1", calls.Load())
	}
}
func TestLoadRetriesSourceError(t *testing.T) {
	var calls int
	g := NewGroup(t.Name(), 1024, GetterFunc(func(string) ([]byte, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("temporary")
		}
		return []byte("ok"), nil
	}))
	if _, e := g.Get("k"); e == nil {
		t.Fatal("missing source error")
	}
	if v, e := g.Get("k"); e != nil || v.String() != "ok" {
		t.Fatalf("%q %v", v.String(), e)
	}
	if calls != 2 {
		t.Fatalf("calls=%d", calls)
	}
}
