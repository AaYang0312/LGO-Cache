package lru

import "testing"

func TestUpdatePreservesEntry(t *testing.T) {
	c := New(0, nil)
	c.Add("k", String("old"))
	c.Add("k", String("new-value"))
	if v, ok := c.Get("k"); !ok || v.(String) != "new-value" {
		t.Fatalf("updated value: %v %v", v, ok)
	}
	if c.Len() != 1 || c.nowBytes != 10 {
		t.Fatalf("len=%d bytes=%d", c.Len(), c.nowBytes)
	}
	c.Add("k", String("x"))
	if c.nowBytes != 2 {
		t.Fatalf("shrink bytes=%d", c.nowBytes)
	}
	c.RemoveOldest()
	if c.Len() != 0 || c.nowBytes != 0 {
		t.Fatal("removal accounting")
	}
}
func TestUpdateEvictsByRecency(t *testing.T) {
	var evicted []string
	c := New(6, func(k string, v Value) { evicted = append(evicted, k) })
	c.Add("a", String("1"))
	c.Add("b", String("2"))
	c.Add("a", String("1234"))
	if _, ok := c.Get("b"); ok {
		t.Fatal("oldest entry retained")
	}
	if v, ok := c.Get("a"); !ok || v.(String) != "1234" {
		t.Fatal("updated entry missing")
	}
	if c.nowBytes != 5 || len(evicted) != 1 || evicted[0] != "b" {
		t.Fatalf("bytes=%d evicted=%v", c.nowBytes, evicted)
	}
	c.Add("a", String("123456"))
	if c.Len() != 0 || c.nowBytes != 0 {
		t.Fatal("oversized update not evicted")
	}
}
