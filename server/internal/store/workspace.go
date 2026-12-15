package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// RevisionsKept is how many old versions of a workspace are kept per user.
const RevisionsKept = 20

// Workspace is a user's stored document.
type Workspace struct {
	Doc       json.RawMessage
	Version   int64
	UpdatedAt string
}

// Workspace loads the user's workspace; ErrNotFound when they have never saved one.
func (s *Store) Workspace(ctx context.Context, userID int64) (*Workspace, error) {
	w := &Workspace{}
	var doc string
	err := s.DB.QueryRowContext(ctx, `SELECT workspace, version, updated_at FROM workspaces WHERE user_id = ?`, userID).
		Scan(&doc, &w.Version, &w.UpdatedAt)
	if err != nil {
		return nil, notFound(err)
	}
	w.Doc = json.RawMessage(doc)
	return w, nil
}

// ConflictError means the client's expected version is not the stored one.
type ConflictError struct{ Current int64 }

func (e *ConflictError) Error() string {
	return fmt.Sprintf("version conflict (current %d)", e.Current)
}

// SaveResult reports a successful save.
type SaveResult struct {
	Previous  int64
	Version   int64
	UpdatedAt string
	Bytes     int
}

// SaveWorkspace writes a new version in one transaction. build gets the stored document (nil when
// there is none) and returns the document to store; an error from build is returned as is, before
// the version check (a bad document is refused as bad even when it is also stale). When expected
// is not the stored version, a *ConflictError is returned. Every save also adds a revision and
// prunes the user's revisions to RevisionsKept.
func (s *Store) SaveWorkspace(ctx context.Context, userID, expected int64, build func(previous json.RawMessage) ([]byte, error)) (*SaveResult, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var current int64
	var prevDoc sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT version, workspace FROM workspaces WHERE user_id = ?`, userID).Scan(&current, &prevDoc)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	var previous json.RawMessage
	if prevDoc.Valid && prevDoc.String != "" {
		previous = json.RawMessage(prevDoc.String)
	}
	doc, err := build(previous)
	if err != nil {
		return nil, err
	}
	if expected != current {
		return nil, &ConflictError{Current: current}
	}
	now := s.Now()
	next := current + 1
	if current == 0 {
		_, err = tx.ExecContext(ctx, `INSERT INTO workspaces (user_id, workspace, version, updated_at) VALUES (?, ?, ?, ?)`, userID, string(doc), next, now)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE workspaces SET workspace = ?, version = ?, updated_at = ? WHERE user_id = ?`, string(doc), next, now, userID)
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO workspace_revisions (user_id, version, workspace, created_at) VALUES (?, ?, ?, ?)`,
		userID, next, string(doc), now); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM workspace_revisions WHERE user_id = ? AND id NOT IN
		(SELECT id FROM workspace_revisions WHERE user_id = ? ORDER BY id DESC LIMIT ?)`, userID, userID, RevisionsKept); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &SaveResult{Previous: current, Version: next, UpdatedAt: now, Bytes: len(doc)}, nil
}

// CurrentVersion is the stored workspace version (0 when there is none).
func (s *Store) CurrentVersion(ctx context.Context, userID int64) (int64, error) {
	var v int64
	err := s.DB.QueryRowContext(ctx, `SELECT version FROM workspaces WHERE user_id = ?`, userID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return v, err
}

// Revision is one kept version, without its document.
type Revision struct {
	Version   int64  `json:"version"`
	CreatedAt string `json:"created_at"`
}

// Revisions lists the user's kept versions, newest first.
func (s *Store) Revisions(ctx context.Context, userID int64) ([]Revision, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT version, created_at FROM workspace_revisions WHERE user_id = ? ORDER BY version DESC LIMIT ?`,
		userID, RevisionsKept)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Revision{}
	for rows.Next() {
		var r Revision
		if err := rows.Scan(&r.Version, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RevisionDoc loads the document of one kept version.
func (s *Store) RevisionDoc(ctx context.Context, userID, version int64) (json.RawMessage, error) {
	var doc string
	err := s.DB.QueryRowContext(ctx, `SELECT workspace FROM workspace_revisions WHERE user_id = ? AND version = ? ORDER BY id DESC LIMIT 1`,
		userID, version).Scan(&doc)
	if err != nil {
		return nil, notFound(err)
	}
	return json.RawMessage(doc), nil
}
