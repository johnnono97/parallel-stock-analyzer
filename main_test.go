package main

import (
	"math"
	"testing"
)

func testFiles() []stockFile {
	return []stockFile{
		{name: "large.csv", rows: []record{{10, 100}, {20, 200}, {30, 300}, {40, 400}, {50, 500}}},
		{name: "small.csv", rows: []record{{5, 50}, {15, 150}}},
	}
}

func sameStats(a, b stats) bool {
	return a.count == b.count && a.volume == b.volume && a.min == b.min && a.max == b.max && math.Abs(a.sum-b.sum) < 1e-9
}

func TestImplementationsAgree(t *testing.T) {
	files := testFiles()
	want := sequential(files)
	if got := mapReduce(files, 4); !sameStats(got, want) {
		t.Fatalf("parallel = %+v, want %+v", got, want)
	}
	if got, _ := workStealing(files, 4, 2); !sameStats(got, want) {
		t.Fatalf("steal = %+v, want %+v", got, want)
	}
}

func TestDequeClaimsEachTaskOnce(t *testing.T) {
	d := newLockFreeDeque(4)
	d.push(task{id: 1})
	d.push(task{id: 2})
	first, ok := d.steal()
	if !ok || first.id != 1 {
		t.Fatalf("steal = %+v, %v", first, ok)
	}
	second, ok := d.pop()
	if !ok || second.id != 2 {
		t.Fatalf("pop = %+v, %v", second, ok)
	}
	if _, ok := d.pop(); ok {
		t.Fatal("empty deque returned a task")
	}
}
