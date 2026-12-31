// Package store keeps each viewer's avatar choices in SQLite, so a viewer
// who picked the bot and a gold name tag has them next stream too. It uses
// a pure-Go SQLite (no cgo), so the binary still cross-compiles.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	_ "modernc.org/sqlite" // the "sqlite" driver
)

// Viewer is what's remembered about one viewer. Empty fields mean "not
// chosen": the avatar engine picks.
type Viewer struct {
	ID        string    `json:"id"` // platform:user id
	Pack      string    `json:"pack,omitempty"`
	Sprite    string    `json:"sprite,omitempty"`
	Color     string    `json:"color,omitempty"`
	Show      string    `json:"show,omitempty"` // ShowHero or ShowOwn, once they've said which
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
}

// What a viewer who plays questwright shows up as. "" is their own avatar if
// they've picked one, and their hero if they haven't.
const (
	ShowHero = "hero"
	ShowOwn  = "own"
)

// Store is an open database.
type Store struct {
	db *sql.DB
}

// migrations upgrade the schema one step each. Append; never edit one
// that has shipped.
var migrations = []string{
	`CREATE TABLE viewers (
		id         TEXT PRIMARY KEY,
		pack       TEXT NOT NULL DEFAULT '',
		sprite     TEXT NOT NULL DEFAULT '',
		color      TEXT NOT NULL DEFAULT '',
		first_seen INTEGER NOT NULL,
		last_seen  INTEGER NOT NULL
	)`,
	`ALTER TABLE viewers ADD COLUMN show TEXT NOT NULL DEFAULT ''`,
}

// Open opens (or creates) the database at path and brings its schema up
// to date. ":memory:" is a database that lives as long as the Store.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=secure_delete(1)"
	if path == ":memory:" {
		dsn = "file::memory:?_pragma=foreign_keys(1)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; SQLite serializes anyway, and :memory: needs one connection
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	if path != ":memory:" {
		if err := s.scrub(); err != nil {
			db.Close()
			return nil, err
		}
	}
	return s, nil
}

// scrubbed marks a file as having nothing left in it from before deleting
// wiped what it deleted. It's application_id and not a schema version, so an
// older spritewright still opens the file.
const scrubbed = 0x53507731

// scrub gets rid of deleted viewers an older spritewright left in the file.
// Later deletes clean up after themselves, so it's once per file.
func (s *Store) scrub() error {
	var id int
	if err := s.db.QueryRow(`PRAGMA application_id`).Scan(&id); err != nil {
		return err
	}
	if id != scrubbed {
		if _, err := s.db.Exec(`VACUUM`); err != nil {
			return nil // something else has it open; there's always the next start
		}
		if _, err := s.db.Exec(fmt.Sprintf(`PRAGMA application_id = %d`, scrubbed)); err != nil {
			return err
		}
	}
	return s.flush()
}

// flush empties the write-ahead log into the file. Until then the log still
// has rows as they were before they changed.
func (s *Store) flush() error {
	var busy, log, done int
	return s.db.QueryRow(`PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &log, &done)
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Version is the schema version the database is at.
func (s *Store) Version() (int, error) {
	var v int
	err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v)
	return v, err
}

func (s *Store) migrate(ctx context.Context) error {
	v, err := s.Version()
	if err != nil {
		return err
	}
	if v > len(migrations) {
		return fmt.Errorf("database schema %d is newer than this spritewright (%d): update spritewright", v, len(migrations))
	}
	for i := v; i < len(migrations); i++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Get returns a viewer, or ok=false when they've never been seen.
func (s *Store) Get(id string) (v Viewer, ok bool, err error) {
	var first, last int64
	err = s.db.QueryRow(`SELECT id, pack, sprite, color, show, first_seen, last_seen FROM viewers WHERE id = ?`, id).
		Scan(&v.ID, &v.Pack, &v.Sprite, &v.Color, &v.Show, &first, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return Viewer{}, false, nil
	}
	if err != nil {
		return Viewer{}, false, err
	}
	v.FirstSeen, v.LastSeen = time.UnixMilli(first).UTC(), time.UnixMilli(last).UTC()
	return v, true, nil
}

// Seen records that a viewer was here at t, adding them if they're new.
func (s *Store) Seen(id string, t time.Time) error {
	ms := t.UnixMilli()
	_, err := s.db.Exec(`INSERT INTO viewers (id, first_seen, last_seen) VALUES (?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET last_seen = max(last_seen, excluded.last_seen)`, id, ms, ms)
	return err
}

// SetLook remembers a viewer's pack and sprite. Picking one is choosing to
// show it, so what they said before about their hero goes.
func (s *Store) SetLook(id, pack, sprite string, t time.Time) error {
	ms := t.UnixMilli()
	_, err := s.db.Exec(`INSERT INTO viewers (id, pack, sprite, first_seen, last_seen) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET pack = excluded.pack, sprite = excluded.sprite, show = '', last_seen = max(last_seen, excluded.last_seen)`,
		id, pack, sprite, ms, ms)
	return err
}

// SetShow remembers whether a viewer shows up as their hero or their own
// avatar: ShowHero or ShowOwn.
func (s *Store) SetShow(id, show string, t time.Time) error {
	ms := t.UnixMilli()
	_, err := s.db.Exec(`INSERT INTO viewers (id, show, first_seen, last_seen) VALUES (?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET show = excluded.show, last_seen = max(last_seen, excluded.last_seen)`,
		id, show, ms, ms)
	return err
}

// SetColor remembers a viewer's name tag colour.
func (s *Store) SetColor(id, color string, t time.Time) error {
	ms := t.UnixMilli()
	_, err := s.db.Exec(`INSERT INTO viewers (id, color, first_seen, last_seen) VALUES (?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET color = excluded.color, last_seen = max(last_seen, excluded.last_seen)`,
		id, color, ms, ms)
	return err
}

// Forget deletes everything kept about a viewer, and leaves nothing of it in
// the file: secure_delete overwrites the row, and flush drops the log's copies.
func (s *Store) Forget(id string) error {
	if _, err := s.db.Exec(`DELETE FROM viewers WHERE id = ?`, id); err != nil {
		return err
	}
	return s.flush()
}

// Count is how many viewers are remembered.
func (s *Store) Count() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM viewers`).Scan(&n)
	return n, err
}

// exportFile is the JSON export's shape.
type exportFile struct {
	Format  int      `json:"format"`
	Viewers []Viewer `json:"viewers"`
}

// Export writes every viewer as JSON, oldest first.
func (s *Store) Export(w io.Writer) error {
	rows, err := s.db.Query(`SELECT id, pack, sprite, color, show, first_seen, last_seen FROM viewers ORDER BY first_seen, id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := exportFile{Format: 1, Viewers: []Viewer{}}
	for rows.Next() {
		var v Viewer
		var first, last int64
		if err := rows.Scan(&v.ID, &v.Pack, &v.Sprite, &v.Color, &v.Show, &first, &last); err != nil {
			return err
		}
		v.FirstSeen, v.LastSeen = time.UnixMilli(first).UTC(), time.UnixMilli(last).UTC()
		out.Viewers = append(out.Viewers, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// Import reads an export and merges it in: choices in the file win, first
// seen keeps the earlier time and last seen the later. It returns how many
// viewers it read.
func (s *Store) Import(r io.Reader) (int, error) {
	var in exportFile
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return 0, fmt.Errorf("import: %w", err)
	}
	if in.Format != 1 {
		return 0, fmt.Errorf("import: format %d; this spritewright reads format 1", in.Format)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	for i, v := range in.Viewers {
		if v.ID == "" || v.FirstSeen.IsZero() || v.LastSeen.IsZero() {
			return 0, fmt.Errorf("import: viewer %d needs an id, first_seen and last_seen", i)
		}
		_, err := tx.Exec(`INSERT INTO viewers (id, pack, sprite, color, show, first_seen, last_seen) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET pack = excluded.pack, sprite = excluded.sprite, color = excluded.color, show = excluded.show,
				first_seen = min(first_seen, excluded.first_seen), last_seen = max(last_seen, excluded.last_seen)`,
			v.ID, v.Pack, v.Sprite, v.Color, v.Show, v.FirstSeen.UnixMilli(), v.LastSeen.UnixMilli())
		if err != nil {
			return 0, err
		}
	}
	return len(in.Viewers), tx.Commit()
}
