#!/usr/bin/env python3
"""Run the benchmark experiments and create CSV summaries and SVG plots."""

import argparse
import csv
import datetime as dt
import math
import os
from pathlib import Path
import platform
import re
import statistics
import subprocess
import sys


DURATION_PART = re.compile(r"([0-9]+(?:\.[0-9]+)?)(ns|us|µs|ms|s|m|h)")
UNITS_NS = {"ns": 1, "us": 1_000, "µs": 1_000, "ms": 1_000_000,
            "s": 1_000_000_000, "m": 60_000_000_000,
            "h": 3_600_000_000_000}


def duration_ns(value):
    # Windows may decode Go's microsecond symbol as "Âµ" depending on the
    # active console encoding. Normalize all common forms before parsing.
    value = value.replace("Âµ", "us").replace("µ", "us").replace("μ", "us")
    if value == "0s":
        return 0
    parts = DURATION_PART.findall(value)
    if not parts:
        raise ValueError(f"cannot parse Go duration: {value}")
    return round(sum(float(number) * UNITS_NS[unit] for number, unit in parts))


def run(command, cwd):
    return subprocess.run(command, cwd=cwd, text=True, check=True,
                          capture_output=True).stdout


def measure(binary, mode, workers, chunk_size, iterations, input_dir, cwd):
    output = run([
        str(binary), "--mode", mode, "--threads", str(workers),
        "--chunk-size", str(chunk_size), "--iterations", str(iterations),
        "--input", input_dir,
    ], cwd)
    first = output.splitlines()[0]
    fields = dict(re.findall(r"(\w+)=([^\s]+)", first))
    task_match = re.search(r"tasks_per_worker=\[([^]]*)]", output)
    return {
        "elapsed_ns": duration_ns(fields["time"]),
        "elapsed_text": fields["time"],
        "rows": int(fields["rows"]),
        "tasks_per_worker": task_match.group(1).replace(" ", ",") if task_match else "",
    }


def svg_plot(path, title, rows):
    width, height = 900, 560
    left, right, top, bottom = 90, 35, 75, 80
    plot_w, plot_h = width-left-right, height-top-bottom
    workers = [row["workers"] for row in rows]
    values = [row["speedup"] for row in rows]
    ymax = max(max(values), max(workers), 1) * 1.1
    x = lambda w: left + (w-min(workers))/(max(workers)-min(workers))*plot_w
    y = lambda v: top + plot_h - v/ymax*plot_h
    lines = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}">',
        '<rect width="100%" height="100%" fill="white"/>',
        f'<text x="{width/2}" y="38" text-anchor="middle" font-family="Arial" font-size="25" font-weight="bold">{title}</text>',
        f'<line x1="{left}" y1="{top}" x2="{left}" y2="{top+plot_h}" stroke="#222" stroke-width="2"/>',
        f'<line x1="{left}" y1="{top+plot_h}" x2="{left+plot_w}" y2="{top+plot_h}" stroke="#222" stroke-width="2"/>',
    ]
    for tick in range(0, math.ceil(ymax)+1, 2):
        yy = y(tick)
        lines += [f'<line x1="{left}" y1="{yy}" x2="{left+plot_w}" y2="{yy}" stroke="#ddd"/>',
                  f'<text x="{left-12}" y="{yy+5}" text-anchor="end" font-family="Arial" font-size="14">{tick}</text>']
    for worker in workers:
        xx = x(worker)
        lines.append(f'<text x="{xx}" y="{top+plot_h+30}" text-anchor="middle" font-family="Arial" font-size="15">{worker}</text>')
    ideal = " ".join(f"{x(w)},{y(w)}" for w in workers)
    actual = " ".join(f"{x(row['workers'])},{y(row['speedup'])}" for row in rows)
    lines += [
        f'<polyline points="{ideal}" fill="none" stroke="#999" stroke-width="2" stroke-dasharray="8 6"/>',
        f'<polyline points="{actual}" fill="none" stroke="#2563eb" stroke-width="4"/>',
    ]
    for row in rows:
        xx, yy = x(row["workers"]), y(row["speedup"])
        lines += [f'<circle cx="{xx}" cy="{yy}" r="6" fill="#2563eb"/>',
                  f'<text x="{xx}" y="{yy-13}" text-anchor="middle" font-family="Arial" font-size="14">{row["speedup"]:.2f}x</text>']
    lines += [
        f'<text x="{left+plot_w/2}" y="{height-20}" text-anchor="middle" font-family="Arial" font-size="17">Worker goroutines</text>',
        f'<text x="24" y="{top+plot_h/2}" transform="rotate(-90 24 {top+plot_h/2})" text-anchor="middle" font-family="Arial" font-size="17">Speedup</text>',
        f'<line x1="{width-220}" y1="52" x2="{width-180}" y2="52" stroke="#2563eb" stroke-width="4"/><text x="{width-170}" y="57" font-family="Arial" font-size="14">Measured</text>',
        f'<line x1="{width-220}" y1="72" x2="{width-180}" y2="72" stroke="#999" stroke-width="2" stroke-dasharray="8 6"/><text x="{width-170}" y="77" font-family="Arial" font-size="14">Ideal</text>',
        '</svg>'
    ]
    path.write_text("\n".join(lines), encoding="utf-8")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repetitions", type=int, default=10)
    parser.add_argument("--workers", type=int, nargs="+", default=[2, 4, 6, 8, 12])
    parser.add_argument("--chunk-size", type=int, default=10000)
    parser.add_argument("--iterations", type=int, default=100,
                        help="calculations averaged inside each measured run")
    parser.add_argument("--input", default="data")
    parser.add_argument("--output", default="benchmark_results")
    args = parser.parse_args()
    if args.repetitions < 2 or args.iterations < 1 or any(w < 1 for w in args.workers):
        parser.error("use at least two repetitions, positive iterations, and positive worker counts")

    root = Path(__file__).resolve().parent
    output_dir = root / args.output
    output_dir.mkdir(parents=True, exist_ok=True)
    binary = root / ("stock_benchmark.exe" if os.name == "nt" else "stock_benchmark")
    run(["go", "build", "-o", str(binary), "."], root)

    records = []
    try:
        configurations = [("sequential", 1)]
        configurations += [(mode, workers) for mode in ("parallel", "steal") for workers in args.workers]
        for mode, workers in configurations:
            measure(binary, mode, workers, args.chunk_size, args.iterations, args.input, root)  # warm-up
            for repetition in range(1, args.repetitions + 1):
                result = measure(binary, mode, workers, args.chunk_size, args.iterations, args.input, root)
                record = {"mode": mode, "workers": workers, "repetition": repetition, **result}
                records.append(record)
                print(f"{mode:10} workers={workers:2} run={repetition:2} time={result['elapsed_text']}")
    finally:
        binary.unlink(missing_ok=True)

    raw_path = output_dir / "raw_results.csv"
    with raw_path.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.DictWriter(handle, fieldnames=records[0].keys())
        writer.writeheader()
        writer.writerows(records)

    baseline_values = [r["elapsed_ns"] for r in records if r["mode"] == "sequential"]
    baseline_mean = statistics.fmean(baseline_values)
    summaries = []
    for mode, workers in [("sequential", 1)] + [(m, w) for m in ("parallel", "steal") for w in args.workers]:
        values = [r["elapsed_ns"] for r in records if r["mode"] == mode and r["workers"] == workers]
        mean_ns = statistics.fmean(values)
        summaries.append({
            "mode": mode, "workers": workers, "repetitions": len(values),
            "mean_ms": mean_ns / 1_000_000,
            "median_ms": statistics.median(values) / 1_000_000,
            "stdev_ms": statistics.stdev(values) / 1_000_000,
            "speedup": baseline_mean / mean_ns if mean_ns else float("nan"),
        })

    summary_path = output_dir / "summary.csv"
    with summary_path.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.DictWriter(handle, fieldnames=summaries[0].keys())
        writer.writeheader()
        writer.writerows(summaries)

    for mode, title in (("parallel", "Static Map-Reduce Speedup"), ("steal", "Work-Stealing Speedup")):
        svg_plot(output_dir / f"{mode}_speedup.svg", title,
                 [r for r in summaries if r["mode"] == mode])

    metadata = [
        f"timestamp={dt.datetime.now().astimezone().isoformat()}",
        f"host={platform.node()}", f"platform={platform.platform()}",
        f"python={platform.python_version()}",
        "go=" + run(["go", "version"], root).strip(),
        f"repetitions={args.repetitions}", f"workers={args.workers}",
        f"iterations_per_run={args.iterations}",
        f"chunk_size={args.chunk_size}", f"input={args.input}",
    ]
    (output_dir / "metadata.txt").write_text("\n".join(metadata) + "\n", encoding="utf-8")
    if any(r["elapsed_ns"] == 0 for r in records):
        print("WARNING: At least one run measured 0 ns. Increase the workload before drawing conclusions.", file=sys.stderr)
    print(f"\nResults written to {output_dir}")


if __name__ == "__main__":
    main()
