package main

import (
	"runtime"
	"sync/atomic"
)

type task struct {
	id       int
	file     int
	startRow int
	endRow   int
}

func makeTasks(files []stockFile, chunkSize int) []task {
	var tasks []task
	for fileID, file := range files {
		for start := 0; start < len(file.rows); start += chunkSize {
			end := start + chunkSize
			if end > len(file.rows) {
				end = len(file.rows)
			}
			tasks = append(tasks, task{id: len(tasks), file: fileID, startRow: start, endRow: end})
		}
	}
	return tasks
}

func workStealing(files []stockFile, workers, chunkSize int) (stats, []uint64) {
	tasks := makeTasks(files, chunkSize)
	capacities := make([]int, workers)
	for _, work := range tasks {
		capacities[work.file%workers]++
	}
	deques := make([]*lockFreeDeque, workers)
	for i := range deques {
		deques[i] = newLockFreeDeque(capacities[i] + 1)
	}
	for _, work := range tasks {
		owner := work.file % workers
		deques[owner].push(work)
	}
	partials := make([]stats, len(tasks))

	processed := make([]uint64, workers)
	var remaining int64

	atomic.StoreInt64(&remaining, int64(len(tasks)))
	done := make(chan struct{}, workers)
	for id := 0; id < workers; id++ {
		go func(id int) {
			victim := (id + 1) % workers
			for atomic.LoadInt64(&remaining) > 0 {
				work, ok := deques[id].pop()
				if !ok {

					for checked := 0; checked < workers-1 && !ok; checked++ {
						work, ok = deques[victim].steal()
						victim = (victim + 1) % workers
						if victim == id {
							victim = (victim + 1) % workers
						}
					}
				}
				if !ok {

					runtime.Gosched()
					continue
				}
				partials[work.id] = analyze(files[work.file].rows[work.startRow:work.endRow])
				atomic.AddUint64(&processed[id], 1)
				atomic.AddInt64(&remaining, -1)
			}
			done <- struct{}{}
		}(id)
	}
	for i := 0; i < workers; i++ {
		<-done
	}
	total := emptyStats()
	for _, partial := range partials {
		total.merge(partial)
	}
	counts := make([]uint64, workers)
	for i := range processed {
		counts[i] = atomic.LoadUint64(&processed[i])
	}
	return total, counts
}
