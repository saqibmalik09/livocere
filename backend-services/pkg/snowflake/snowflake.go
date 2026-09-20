// Package snowflake generates 64-bit time-sortable IDs:
//
//	41 bits  milliseconds since custom epoch (2026-01-01 UTC)
//	 8 bits  cell (region shard) — embedded so any ID routes to its home cell
//	 5 bits  worker within the cell
//	10 bits  per-millisecond sequence (1024 IDs/ms/worker)
//
// No UUIDs on hot tables; IDs sort by creation time so keyset pagination
// on PRIMARY KEY is also time pagination.
package snowflake

import (
	"errors"
	"sync"
	"time"
)

const (
	cellBits   = 8
	workerBits = 5
	seqBits    = 10

	maxCell   = 1<<cellBits - 1
	maxWorker = 1<<workerBits - 1
	maxSeq    = 1<<seqBits - 1

	timeShift   = cellBits + workerBits + seqBits
	cellShift   = workerBits + seqBits
	workerShift = seqBits
)

// Epoch is 2026-01-01T00:00:00Z in Unix milliseconds.
const Epoch int64 = 1767225600000

// Generator is safe for concurrent use.
type Generator struct {
	mu     sync.Mutex
	cell   int64
	worker int64
	lastMS int64
	seq    int64
}

// New validates the cell/worker and returns a generator.
func New(cell, worker int) (*Generator, error) {
	if cell < 0 || cell > maxCell {
		return nil, errors.New("snowflake: cell out of range [0,255]")
	}
	if worker < 0 || worker > maxWorker {
		return nil, errors.New("snowflake: worker out of range [0,31]")
	}
	return &Generator{cell: int64(cell), worker: int64(worker)}, nil
}

// Next returns the next ID. It never blocks longer than ~1ms (sequence
// overflow waits for the next millisecond tick).
func (g *Generator) Next() int64 {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now().UnixMilli()
	if now < g.lastMS {
		// Clock went backwards: hold the line at lastMS; sequence keeps us unique.
		now = g.lastMS
	}
	if now == g.lastMS {
		g.seq = (g.seq + 1) & maxSeq
		if g.seq == 0 {
			for now <= g.lastMS {
				time.Sleep(200 * time.Microsecond)
				now = time.Now().UnixMilli()
			}
		}
	} else {
		g.seq = 0
	}
	g.lastMS = now

	return (now-Epoch)<<timeShift | g.cell<<cellShift | g.worker<<workerShift | g.seq
}

// Cell extracts the cell shard from any snowflake ID.
func Cell(id int64) int {
	return int(id >> cellShift & maxCell)
}

// Time extracts the creation time of an ID.
func Time(id int64) time.Time {
	return time.UnixMilli(id>>timeShift + Epoch)
}
