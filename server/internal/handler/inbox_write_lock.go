package handler

// Contango patch 34 (docs/contango/PATCHES.md): one person's inbox writes queue
// instead of deadlocking.

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// withInboxWriteLock runs an inbox write of one recipient in a transaction that
// first takes one advisory lock per recipient. Reading, archiving, snoozing or
// deleting a row also writes every sibling row on its issue, so two such writes
// of the same person's rows on one issue updated the same rows in different
// orders and deadlocked: Postgres aborted one after its 1s deadlock_timeout and
// the client got a 500. One person's writes now queue behind each
// other; other people's never wait. A deadlock with a writer that does not take
// the lock (notification delivery, auto-archive, the trimmer) is retried once.
//
// The key keeps its "inbox-read:" name so a server from before the rename and
// this one serialize on the same lock during a deploy.
func (h *Handler) withInboxWriteLock(ctx context.Context, recipientID string, fn func(q *db.Queries) error) error {
	err := h.inboxWriteTx(ctx, recipientID, fn)
	if isInboxDeadlock(err) {
		err = h.inboxWriteTx(ctx, recipientID, fn)
	}
	return err
}

func (h *Handler) inboxWriteTx(ctx context.Context, recipientID string, fn func(q *db.Queries) error) error {
	if h.TxStarter == nil {
		return fn(h.Queries)
	}
	tx, err := h.TxStarter.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", "inbox-read:"+recipientID); err != nil {
		return err
	}
	if err := fn(h.Queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// lockInboxWriter takes the same per-recipient lock inside a transaction the
// caller opened itself (upstream's snooze paths, MUL-11141, run their own
// transaction with a per-issue lock). Take it before any other inbox lock.
func lockInboxWriter(ctx context.Context, tx pgx.Tx, recipientID string) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", "inbox-read:"+recipientID)
	return err
}

func isInboxDeadlock(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40P01"
}
