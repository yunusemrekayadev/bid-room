package api

import (
	"context"
	"crypto/hmac"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	DB    *pgxpool.Pool
	Vault Vault
}

type Tender struct {
	ID      string    `json:"id"`
	TitleEN string    `json:"title_en"`
	TitleTR string    `json:"title_tr"`
	DescEN  string    `json:"description_en"`
	DescTR  string    `json:"description_tr"`
	Closes  time.Time `json:"closes_at"`
	Open    bool      `json:"open"`
}

type Receipt struct {
	ID       string    `json:"id"`
	Received time.Time `json:"received_at"`
}

type Proposal struct {
	Receipt
	Bidder   string `json:"bidder"`
	Amount   int64  `json:"amount_minor"`
	LeadDays int    `json:"lead_days"`
	Summary  string `json:"summary"`
}

func (s Store) Tenders(ctx context.Context) ([]Tender, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT id, title_en, title_tr, description_en, description_tr, closes_at,
		       clock_timestamp() < closes_at FROM tender ORDER BY closes_at > statement_timestamp() DESC, closes_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Tender])
}

func (s Store) Receipt(ctx context.Context, tender, bidder string) (*Receipt, error) {
	var receipt Receipt
	err := s.DB.QueryRow(ctx, "SELECT id::text, received_at FROM sealed_bid WHERE tender_id = $1 AND bidder = $2",
		tender, bidder).Scan(&receipt.ID, &receipt.Received)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &receipt, err
}

func deadline(ctx context.Context, tx pgx.Tx, tender string) (time.Time, time.Time, error) {
	var closes, now time.Time
	// Taking the lock first keeps an opening review behind any admitted submission.
	err := tx.QueryRow(ctx, "SELECT closes_at FROM tender WHERE id = $1 FOR UPDATE", tender).Scan(&closes)
	if errors.Is(err, pgx.ErrNoRows) {
		return closes, now, ErrMissing
	}
	if err != nil {
		return closes, now, err
	}
	err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now)
	return closes, now, err
}

func (s Store) Submit(ctx context.Context, tender, bidder string, input Bid) (Receipt, bool, error) {
	bid, err := input.normalize()
	if err != nil {
		return Receipt{}, false, err
	}
	contextData := associated(tender, bidder, bid.RequestID)
	ciphertext, fingerprint, err := s.Vault.seal(bid, contextData)
	if err != nil {
		return Receipt{}, false, err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return Receipt{}, false, err
	}
	defer tx.Rollback(ctx)
	_, _, err = deadline(ctx, tx, tender)
	if err != nil {
		return Receipt{}, false, err
	}
	var receipt Receipt
	var saved []byte
	err = tx.QueryRow(ctx, "SELECT id::text, received_at, fingerprint FROM sealed_bid WHERE tender_id = $1 AND bidder = $2",
		tender, bidder).Scan(&receipt.ID, &receipt.Received, &saved)
	if err == nil {
		if receipt.ID == bid.RequestID && hmac.Equal(saved, fingerprint) {
			return receipt, false, nil
		}
		return Receipt{}, false, ErrRepeat
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Receipt{}, false, err
	}

	// Sample the database clock once for both acceptance and the durable receipt.
	err = tx.QueryRow(ctx, `
		WITH instant AS MATERIALIZED (SELECT clock_timestamp() AS received)
		INSERT INTO sealed_bid (id, tender_id, bidder, received_at, ciphertext, fingerprint)
		SELECT $1, $2, $3, instant.received, $4, $5 FROM tender, instant
		WHERE tender.id = $2 AND instant.received < tender.closes_at
		ON CONFLICT (id) DO NOTHING RETURNING id::text, received_at`,
		bid.RequestID, tender, bidder, ciphertext, fingerprint).Scan(&receipt.ID, &receipt.Received)
	if errors.Is(err, pgx.ErrNoRows) {
		var open bool
		err = tx.QueryRow(ctx, "SELECT clock_timestamp() < closes_at FROM tender WHERE id = $1", tender).Scan(&open)
		if err != nil {
			return Receipt{}, false, err
		}
		if !open {
			return Receipt{}, false, ErrClosed
		}
		return Receipt{}, false, ErrRepeat
	}
	if err != nil {
		return Receipt{}, false, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO audit_event (tender_id, actor, action, receipt_id, occurred_at)
		VALUES ($1, $2, 'bid_received', $3, $4)`, tender, bidder, receipt.ID, receipt.Received); err != nil {
		return Receipt{}, false, err
	}
	err = tx.Commit(ctx)
	return receipt, err == nil, err
}

func (s Store) Review(ctx context.Context, tender, reviewer string) ([]Proposal, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	closes, now, err := deadline(ctx, tx, tender)
	if err != nil {
		return nil, err
	}
	if isOpen(closes, now) {
		return nil, ErrLocked
	}
	rows, err := tx.Query(ctx, `SELECT id::text, bidder, received_at, ciphertext
		FROM sealed_bid WHERE tender_id = $1 ORDER BY received_at, id`, tender)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	proposals := make([]Proposal, 0)
	for rows.Next() {
		var proposal Proposal
		var ciphertext []byte
		if err := rows.Scan(&proposal.ID, &proposal.Bidder, &proposal.Received, &ciphertext); err != nil {
			return nil, err
		}
		bid, err := s.Vault.open(ciphertext, associated(tender, proposal.Bidder, proposal.ID))
		if err != nil {
			return nil, err
		}
		proposal.Amount, proposal.LeadDays, proposal.Summary = bid.Amount, bid.LeadDays, bid.Summary
		proposals = append(proposals, proposal)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO audit_event (tender_id, actor, action) VALUES ($1, $2, 'review_opened')",
		tender, reviewer); err != nil {
		return nil, err
	}
	err = tx.Commit(ctx)
	return proposals, err
}
