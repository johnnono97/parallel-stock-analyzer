package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type record struct {
	close  float64
	volume uint64
}

type stockFile struct {
	name string
	rows []record
}

func loadData(dir string) ([]stockFile, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.csv"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return nil, fmt.Errorf("no CSV files found in %q", dir)
	}
	files := make([]stockFile, 0, len(paths))
	for _, path := range paths {
		rows, err := loadCSV(path)
		if err != nil {
			return nil, err
		}
		files = append(files, stockFile{name: filepath.Base(path), rows: rows})
	}
	return files, nil
}

func loadCSV(path string) ([]record, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(header) != 3 || strings.ToLower(header[1]) != "close" || strings.ToLower(header[2]) != "volume" {
		return nil, fmt.Errorf("%s: expected header date,close,volume", path)
	}
	rows := make([]record, 0, 1024) // initialize rows--a record data structure
	for line := 2; ; line++ {
		fields, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, line, err)
		}
		if len(fields) != 3 {
			return nil, fmt.Errorf("%s:%d: expected 3 columns", path, line)
		}
		closePrice, err := strconv.ParseFloat(fields[1], 64) // parse second column
		if err != nil {                                      // if error in parsing: return error and line number
			return nil, fmt.Errorf("%s:%d: invalid close: %w", path, line, err)
		}
		volume, err := strconv.ParseUint(fields[2], 10, 64) // parse third column
		if err != nil {                                     // if error in parsing: return error and line number
			return nil, fmt.Errorf("%s:%d: invalid volume: %w", path, line, err)
		}
		/// if no errors: append new record to rows
		rows = append(rows, record{close: closePrice, volume: volume})
	}
	return rows, nil
}
