package chat

import (
	"testing"
)

func TestReserveRejectsConcurrentSession(t *testing.T) {
	o := &Orchestrator{running: map[string]*runHandle{}}
	release, ok := o.Reserve("sess_1")
	if !ok {
		t.Fatal("首次占用应成功")
	}
	if _, ok := o.Reserve("sess_1"); ok {
		t.Fatal("同一会话未释放前不应允许再次占用")
	}
	if !o.IsRunning("sess_1") {
		t.Fatal("占用期间 IsRunning 应返回 true")
	}
	release()
	if o.IsRunning("sess_1") {
		t.Fatal("释放后 IsRunning 应返回 false")
	}
	if _, ok := o.Reserve("sess_1"); !ok {
		t.Fatal("释放后应可重新占用")
	}
}

func TestCancelDuringReservationMarksHandle(t *testing.T) {
	o := &Orchestrator{running: map[string]*runHandle{}}
	release, ok := o.Reserve("sess_2")
	if !ok {
		t.Fatal("占用失败")
	}
	defer release()
	if !o.Cancel("sess_2") {
		t.Fatal("已占用会话应可取消")
	}
	o.mu.Lock()
	cancelled := o.running["sess_2"].cancelled
	o.mu.Unlock()
	if !cancelled {
		t.Fatal("未绑定 cancel 前取消应记录标记，Chat 接管时据此中止")
	}
	if o.Cancel("not_exists") {
		t.Fatal("不存在的会话取消应返回 false")
	}
}
