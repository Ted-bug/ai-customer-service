package singleflight

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDoMergesConcurrentCalls(t *testing.T) {
	var g Group
	var runs atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			_ = g.Do("k", func() error {
				runs.Add(1)
				time.Sleep(20 * time.Millisecond)
				return nil
			})
		})
	}
	wg.Wait()
	if runs.Load() != 1 {
		t.Fatalf("同一键的并发调用应只执行一次，实际 %d 次", runs.Load())
	}
}

func TestDoAllowsDifferentKeys(t *testing.T) {
	var g Group
	var runs atomic.Int32
	var wg sync.WaitGroup
	for _, key := range []string{"a", "b", "c"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			_ = g.Do(key, func() error { runs.Add(1); return nil })
		}(key)
	}
	wg.Wait()
	if runs.Load() != 3 {
		t.Fatalf("不同键应各自执行，实际 %d 次", runs.Load())
	}
}
