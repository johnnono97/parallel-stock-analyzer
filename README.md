# Parallel Stock CSV Analyzer

A Go program that computes statistics over a folder of stock-price CSV files (row count, average / min / max closing price, total volume) in three ways, so the parallel strategies can be compared:

| Mode | Strategy |
|---|---|
| `sequential` | One file at a time. The baseline and the trusted answer for tests. |
| `parallel` | Static map-reduce: each worker gets a fixed slice of files, then all workers meet at a barrier (built from a mutex, `sync.Cond`, and a generation counter) before the results are merged. |
| `steal` | Work stealing: files are split into chunks of at most 10,000 rows. Each worker pops chunks from its own **lock-free deque**, and idle workers steal from the top of other workers' deques using compare-and-swap. |

## Why work stealing wins

The 12 input files are deliberately uneven. AAPL has 240,000 rows and XOM has 125, and AAPL alone is about half the 480,875 total rows. With static scheduling, whichever worker gets AAPL does half the work no matter how many workers there are, so speedup caps at about 2x. Work stealing splits AAPL into 24 chunks that any idle worker can take.

## Results

12-core Linux node, 1 warm-up run plus 10 measured repetitions per configuration (each repetition averages 100 calculations).

| Workers | Static map-reduce | Work stealing |
|---|---|---|
| 2 | 1.00x | 1.91x |
| 4 | 1.14x | 3.51x |
| 6 | 1.32x | 4.75x |
| 8 | 1.91x | 5.85x |
| 12 | 1.95x | **7.17x** |

Speedup is relative to the sequential run (14.9 ms).

![Static map-reduce speedup](benchmark_results/parallel_speedup.svg)
![Work-stealing speedup](benchmark_results/steal_speedup.svg)

Full numbers: `benchmark_results/summary.csv` and `benchmark_results/raw_results.csv`.

## Example

```bash
go run . --mode all --threads 4 --chunk-size 10000 --input data
```

```
mode=sequential threads=1 rows=480875
average=255.40 min=1.01 max=510.00 volume=2204757795750
mode=parallel threads=4 rows=480875
average=255.40 min=1.01 max=510.00 volume=2204757795750
mode=steal threads=4 rows=480875
average=255.40 min=1.01 max=510.00 volume=2204757795750
tasks_per_worker=[0 26 0 28]
```

All three modes produce identical statistics. `tasks_per_worker` shows how many chunks each worker ended up running after stealing.

## Code

| File | Job |
|---|---|
| `main.go` | CLI flags and timing |
| `data.go` | CSV loading |
| `stats.go` | The per-chunk analysis, merging, the sequential and static map-reduce modes, and the barrier |
| `deque.go` | Fixed-size lock-free deque. The owner pushes and pops at the bottom; thieves take from the top with CAS. When one task is left, the owner and a thief race on the same CAS and exactly one wins. |
| `stealing.go` | Work-stealing scheduler |
| `main_test.go` | Checks that both parallel modes match the sequential results exactly, and unit-tests the deque |
| `benchmark.py` | Runs the benchmark sweep and draws the speedup graphs |
| `slurm-benchmark.sh` | SLURM job script for running the benchmark on an exclusive 12-CPU node |

## Run

Requires Go 1.13+.

```bash
go run . --help                                                    # all options
go run . --mode steal --threads 8 --chunk-size 10000 --input data  # one mode
go test ./...                                                      # tests
python3 benchmark.py --repetitions 10 --iterations 100 --workers 2 4 6 8 12 --chunk-size 10000 --input data
```

## Data

`data/` holds 12 CSV files (header `date,close,volume`) generated with simple deterministic price and volume formulas. They are synthetic, not real market data.
