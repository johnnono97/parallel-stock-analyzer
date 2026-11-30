#!/bin/bash
#
#SBATCH --job-name=stock_benchmark
#SBATCH --output=./slurm/out/%j.%N.stdout
#SBATCH --error=./slurm/out/%j.%N.stderr
#SBATCH --nodes=1
#SBATCH --ntasks=1
#SBATCH --cpus-per-task=12
#SBATCH --mem-per-cpu=900
#SBATCH --exclusive
#SBATCH --time=00:30:00

set -euo pipefail

echo "host=$(hostname)"
echo "job_id=${SLURM_JOB_ID:-unknown}"
echo "cpus_per_task=${SLURM_CPUS_PER_TASK:-unknown}"
taskset -pc $$

python3 benchmark.py --repetitions 10 --iterations 100 --workers 2 4 6 8 12 --chunk-size 10000 --input data
