package trip

import (
	"context"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Godofdeath-dev/avitoLabs/internal/infra/postgres/transaction"
)

// Блокировка на command_id различает конкурентный дубль и занятого водителя.
func (r *Repository) LockCommand(ctx context.Context, id uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()
	query, args, err := sq.Select().Column("pg_advisory_xact_lock(hashtextextended(?, 0))", id.String()).PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return err
	}
	_, err = transaction.GetExecutor(ctx, r.pool).Exec(ctx, query, args...)
	return err
}

func (r *Repository) CommandProcessed(ctx context.Context, id uuid.UUID) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()
	query, args, err := sq.Select("trip_id").From("processed_commands").Where(sq.Eq{"command_id": id}).PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return false, err
	}
	var tripID uuid.UUID
	err = transaction.GetExecutor(ctx, r.pool).QueryRow(ctx, query, args...).Scan(&tripID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (r *Repository) SaveCommand(ctx context.Context, commandID, tripID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()
	query, args, err := sq.Insert("processed_commands").Columns("command_id", "trip_id").Values(commandID, tripID).PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return err
	}
	_, err = transaction.GetExecutor(ctx, r.pool).Exec(ctx, query, args...)
	return err
}
