package main

import (
	"math"
	"sync"
)

// similar to an object that has attributes: count, sum, min, max, and volume
type stats struct {
	count  uint64
	sum    float64
	min    float64
	max    float64
	volume uint64
}

func emptyStats() stats { return stats{min: math.Inf(1), max: math.Inf(-1)} }

func analyze(rows []record) stats {
	s := emptyStats()
	for _, row := range rows {
		s.count++
		s.sum += row.close
		s.volume += row.volume
		if row.close < s.min {
			s.min = row.close
		}
		if row.close > s.max {
			s.max = row.close
		}
	}
	return s
}

func (s *stats) merge(other stats) {
	if other.count == 0 {
		return
	}
	if s.count == 0 {
		s.min, s.max = other.min, other.max
	} else {
		s.min = math.Min(s.min, other.min)
		s.max = math.Max(s.max, other.max)
	}
	s.count += other.count

	s.sum += other.sum

	s.volume += other.volume
}

func sequential(files []stockFile) stats {
	total := emptyStats()
	for _, file := range files {
		total.merge(analyze(file.rows))
	}
	return total
}

type barrier struct {
	mu         sync.Mutex
	cond       *sync.Cond
	needed     int
	arrived    int
	generation int
}

func newBarrier(n int) *barrier {
	b := &barrier{needed: n}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *barrier) wait() {
	b.mu.Lock()
	generation := b.generation
	b.arrived++
	if b.arrived == b.needed {
		b.arrived = 0
		b.generation++
		b.cond.Broadcast()
	} else {
		for generation == b.generation {
			b.cond.Wait()
		}
	}
	b.mu.Unlock()
}

func mapReduce(files []stockFile, workers int) stats {
	partials := make([]stats, workers)
	result := emptyStats()
	b := newBarrier(workers)
	done := make(chan struct{}, workers)
	for id := 0; id < workers; id++ {

		go func(id int) {
			local := emptyStats()
			start := id * len(files) / workers
			end := (id + 1) * len(files) / workers
			for i := start; i < end; i++ {
				local.merge(analyze(files[i].rows))
			}
			partials[id] = local

			b.wait()
			if id == 0 {
				for _, partial := range partials {
					result.merge(partial)
				}
			}
			done <- struct{}{}
		}(id)
	}
	for i := 0; i < workers; i++ {
		<-done
	}
	return result
}
