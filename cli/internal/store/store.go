// database functions over here
// like the store function after the benchmark runnes or the comparision
// additional lfunction like LitsRuns for getting all the runs in a list
// SaveRun, to store after the benchmark has done
// GetRun, to get all the details of the runs happened and save in the database

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"cli/internal/bench"
	"cli/internal/compare"

	_ "modernc.org/sqlite"
)

// database table schema

const schema = `
CREATE TABLE IF NOT EXISTS runs (
	id	INTEGER PRIMARY KEY AUTOINCREMENT,
	created_at	TEXT NOT NULL,
	kind	TEXT NOT NULL,	
	url	TEXT NOT NULL,
	concurrency	INTEGER NOT NULL,
	duration_ms	INTEGER NOT NULL,
	warmup_ms	INTEGER NOT NULL,
	repeats	INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS results (
	id	INTEGER PRIMARY KEY AUTOINCREMENT,
	run_id	INTEGER NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
	model	TEXT NOT NULL,
	batch_size	INTEGER NOT NULL,
	requests	INTEGER NOT NULL DEFAULT 0,
	errors	INTEGER NOT NULL DEFAULT 0,
	rps	REAL NOT NULL DEFAULT 0,
	p50_ms	REAL NOT NULL DEFAULT 0,
	p95_ms	REAL NOT NULL DEFAULT 0,
	p99_ms	REAL NOT NULL DEFAULT 0,
	p95_min_ms	REAL NOT NULL DEFAULT 0,
	p95_max_ms	REAL NOT NULL DEFAULT 0,
	compute_p50_ms	REAL NOT NULL DEFAULT 0,
	overhead_p50_ms	REAL NOT NULL DEFAULT 0,
	cpu_percent		REAL NOT NULL DEFAULT 0,
	peak_mem_mb		REAL NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_results_run ON results(run_id);
`

type Store struct{ db *sql.DB }

// this will says how the run was executed
type RunMeta struct {
	ID          int64         `json:"id"`
	CreatedAt   time.Time     `json:"created_at"`
	Kind        string        `json:"kind"`
	URL         string        `json:"url"`
	Concurrency int           `json:"concurrency"`
	Duration    time.Duration `json:"duration"`
	Warmup      time.Duration `json:"warmup"`
	Repeats     int           `json:"reapeats"`
}

// this is a one line of result list
type RunRow struct {
	ID          int       `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	Kind        string    `json:"kind"`
	Models      string    `json:"models"`
	Rows        string    `json:"rows"`
	Concurrency int       `json:"concurrency"`
	Repeats     int       `json:"repeats"`
}

var ErrNotFound = errors.New("run not found")

// open the database according to the path passed
func Open(path string) (*Store, error) {
	// create the path
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // open only single connection for a CLI
	// keep on eye on the database lock and transaction conflict wait for some time, let the one operation complete.
	if _, err := db.Exec(`PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("Create schema: %w", err)
	}
	return &Store{db: db}, nil
}

// close the database
func (s *Store) Close() error {
	return s.db.Close()
}

// save the benchmark runned in the database
func (s *Store) SaveRun(ctx context.Context, m RunMeta, rs []compare.Summary) (int64, error) {
	// transaction initiation with context support
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// after every commint become harmless
	defer tx.Rollback()

	// Insert parent run metadata
	resp, err := tx.ExecContext(ctx,
		`INSERT INTO runs(created_at, kind, url, concurrency, duration_ms, warmup_ms, repeats)
		VALUES (?,?,?,?,?,?,?)`,
		m.CreatedAt.UTC().Format(time.RFC3339),
		m.Kind,
		m.URL,
		m.Concurrency,
		m.Duration.Milliseconds(),
		m.Warmup.Milliseconds(),
		m.Repeats)
	if err != nil {
		return 0, err
	}
	id, err := resp.LastInsertId()
	if err != nil {
		return 0, err
	}

	// prepare context for repeated child result inserts
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO results(run_id, model, batch_size, requests, errors, rps, p50_ms, p95_ms, p99_ms,
		p95_min_ms, p95_max_ms, compute_p50_ms, overhead_p50_ms, cpu_percent, peak_mem_mb)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	// iterate and execute for each summary item
	for _, r := range rs {
		_, err := stmt.ExecContext(ctx, id, r.Result.MODEL, r.Result.BATCHSIZE, r.Result.REQUESTs, r.Result.ERRORS, r.Result.RPS,
			r.Result.P50MS, r.Result.P95MS, r.Result.P99MS, r.P95Min, r.P95Max, r.Result.ComputeP50MS, r.Result.OverheadP50MS, r.Result.CpuPercent,
			r.Result.PeakMemMB)
		if err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// list every runs from the RunRow and return the RunRow's format to show in the cli latter.
func (s *Store) ListRuns(ctx context.Context, limit int) ([]RunRow, error) {
	// get the details of the rows from the table.
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.created_at, r.kind, r.concurrency, r.repeats,
		        COUNT(x.id), COALESCE(GROUP_CONCAT(DISTINCT x.model), '')
		 FROM runs r LEFT JOIN results x ON x.run_id = r.id
		 GROUP BY r.id ORDER BY r.id DESC LIMIT ?`,
		limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RunRow
	for rows.Next() {
		var r RunRow
		var created string
		if err := rows.Scan(&r.ID, &created, &r.Kind, &r.Concurrency, &r.Repeats, &r.Rows, &r.Models); err != nil {
			return nil, err
		}
		r.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetRun(ctx context.Context, id int64) (RunMeta, []compare.Summary, error) {
	var m RunMeta
	var created string
	var durMS, warmMS int64
	// get the context from the row according to the id
	err := s.db.QueryRowContext(ctx,
		`SELECT id, created_at, kind, url, concurrency, duration_ms, warmup_ms, repeats FROM runs WHERE id = ?`, id).Scan(
		&m.ID, &created, &m.Kind, &m.URL, &m.Concurrency, &durMS, &warmMS, &m.Repeats)
	if errors.Is(err, sql.ErrNoRows) {
		return m, nil, fmt.Errorf("run id %d : %w", id, ErrNotFound)
	}
	if err != nil {
		return m, nil, err
	}
	m.CreatedAt, _ = time.Parse(time.RFC3339, created)
	m.Duration = time.Duration(durMS) * time.Microsecond
	m.Warmup = time.Duration(warmMS) * time.Millisecond

	// get the row according to the id
	rows, err := s.db.QueryContext(ctx,
		`SELECT model, batch_size, requests, errors, rps, p50_ms, p95_ms, p99_ms, p95_min_ms, p95_max_ms,
		        compute_p50_ms, overhead_p50_ms, cpu_percent, peak_mem_mb
		 FROM results WHERE run_id = ? ORDER BY id`, id)
	if err != nil {
		return m, nil, err
	}
	defer rows.Close()

	var out []compare.Summary
	for rows.Next() {
		var r bench.Result
		var s compare.Summary
		if err := rows.Scan(&r.MODEL, &r.BATCHSIZE, &r.REQUESTs, &r.ERRORS, &r.RPS, &r.P50MS, &r.P95MS, &r.P99MS, &s.P95Min,
			&s.P95Max, &r.ComputeP50MS, &r.OverheadP50MS, &r.CpuPercent, &r.PeakMemMB); err != nil {
			return m, nil, err
		}
		s.Result = r
		out = append(out, s)
	}
	return m, out, rows.Err()
}
