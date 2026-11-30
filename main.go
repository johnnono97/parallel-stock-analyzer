package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"
)

func usage() {
	fmt.Fprintf(flag.CommandLine.Output(), `Stock CSV Statistics Analyzer

Usage:
  go run . --mode MODE --input DIRECTORY [options]

Modes:
  sequential  Use one worker
  parallel    Use static map-reduce with a sync.Cond barrier
  steal       Use lock-free deque work stealing
  all         Run all three versions

Options:
`)
	flag.PrintDefaults()
}

func run(mode string, files []stockFile, workers, chunkSize, iterations int) {
	runtime.GOMAXPROCS(workers)
	start := time.Now()
	var result stats
	var tasksPerWorker []uint64

	for i := 0; i < iterations; i++ {
		switch mode {
		case "sequential":
			result = sequential(files)
		case "parallel":
			result = mapReduce(files, workers)
		case "steal":
			result, tasksPerWorker = workStealing(files, workers, chunkSize)
		}
	}
	elapsed := time.Since(start)
	averageElapsed := elapsed / time.Duration(iterations)

	average := result.sum / float64(result.count)
	fmt.Printf("mode=%s threads=%d rows=%d time=%s iterations=%d total_time=%s\n", mode, workers, result.count, averageElapsed, iterations, elapsed)
	fmt.Printf("average=%.2f min=%.2f max=%.2f volume=%d\n", average, result.min, result.max, result.volume)
	if tasksPerWorker != nil {
		fmt.Printf("tasks_per_worker=%v\n", tasksPerWorker)
	}
}

func main() {
	mode := flag.String("mode", "sequential", "sequential, parallel, steal, or all")
	input := flag.String("input", "data", "folder containing CSV files")
	workers := flag.Int("threads", runtime.NumCPU(), "number of worker goroutines")
	chunkSize := flag.Int("chunk-size", 10000, "rows per work-stealing task")
	iterations := flag.Int("iterations", 1, "calculations per timed run; reports average time")
	flag.Usage = usage
	flag.Parse()

	if *workers < 1 || *chunkSize < 1 || *iterations < 1 {
		fmt.Fprintln(os.Stderr, "threads, chunk-size, and iterations must be positive")
		os.Exit(2)
	}
	files, err := loadData(*input)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	if *mode == "all" {
		run("sequential", files, 1, *chunkSize, *iterations)
		run("parallel", files, *workers, *chunkSize, *iterations)
		run("steal", files, *workers, *chunkSize, *iterations)
		return
	}
	if *mode != "sequential" && *mode != "parallel" && *mode != "steal" {
		fmt.Fprintf(os.Stderr, "unknown mode %q\n\n", *mode)
		usage()
		os.Exit(2)
	}
	run(*mode, files, *workers, *chunkSize, *iterations)
}
