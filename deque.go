package main

import "sync/atomic"

type lockFreeDeque struct {
	top    int64
	bottom int64
	items  []task
}

func newLockFreeDeque(capacity int) *lockFreeDeque {
	return &lockFreeDeque{items: make([]task, capacity)}
}

func (d *lockFreeDeque) push(work task) {
	bottom := atomic.LoadInt64(&d.bottom)
	d.items[bottom] = work
	atomic.StoreInt64(&d.bottom, bottom+1)
}

func (d *lockFreeDeque) pop() (task, bool) {
	bottom := atomic.AddInt64(&d.bottom, -1)
	top := atomic.LoadInt64(&d.top)
	if top > bottom {
		atomic.StoreInt64(&d.bottom, top)
		return task{}, false
	}
	// This grabs the task at the bottom (pop)
	work := d.items[bottom]

	// Check if there are still other tasks
	if top == bottom {
		if !atomic.CompareAndSwapInt64(&d.top, top, top+1) {
			atomic.StoreInt64(&d.bottom, top+1)
			return task{}, false
		}
		atomic.StoreInt64(&d.bottom, top+1)
	}

	return work, true
}

func (d *lockFreeDeque) steal() (task, bool) {
	for {
		top := atomic.LoadInt64(&d.top)
		bottom := atomic.LoadInt64(&d.bottom)
		if top >= bottom {
			return task{}, false
		}
		work := d.items[top]
		if atomic.CompareAndSwapInt64(&d.top, top, top+1) {
			return work, true
		}
	}
}
