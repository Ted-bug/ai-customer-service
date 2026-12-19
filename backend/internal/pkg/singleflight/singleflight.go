// Package singleflight 合并同一时刻对同一键的重复加载，避免缓存冷启动时并发重建。
package singleflight

import "sync"

type call struct {
	wg  sync.WaitGroup
	err error
}

// Group 按键合并并发调用。
type Group struct {
	mu sync.Mutex
	m  map[string]*call
}

// Do 执行 fn；同一键已有调用在执行时，等待并复用其结果。
func (g *Group) Do(key string, fn func() error) error {
	g.mu.Lock()
	if g.m == nil {
		g.m = make(map[string]*call)
	}
	if c, ok := g.m[key]; ok {
		g.mu.Unlock()
		c.wg.Wait()
		return c.err
	}
	c := &call{}
	c.wg.Add(1)
	g.m[key] = c
	g.mu.Unlock()

	c.err = fn()
	g.mu.Lock()
	delete(g.m, key)
	g.mu.Unlock()
	c.wg.Done()
	return c.err
}
