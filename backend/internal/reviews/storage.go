package reviews

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type pgStore struct {
	db *sql.DB
}

// NewStore — конструктор, который возвращает Store (интерфейс), а не *pgStore.
// Это позволяет тестам подменить хранилище fake-реализацией.
func NewStore(db *sql.DB) Store {
	return &pgStore{db: db}
}

const reviewColumnsRaw = `id, key_id, sender_id, title, rating, description, status_id, created_at, moderated_by, moderated_at`
const reviewColumnsWithSender = `r.id, r.key_id, r.sender_id, r.title, r.rating, r.description, r.status_id, r.created_at, r.moderated_by, r.moderated_at, COALESCE(u.name, '') AS sender_name`

// reviewFields — порядок совпадает с reviewColumns*.
// NULL в moderated_* сканируется в nil-указатель.
func reviewFields(r *Review) []any {
	return []any{
		&r.ID, &r.KeyID, &r.SenderID,
		&r.Title, &r.Rating, &r.Description, &r.StatusID, &r.CreatedAt,
		&r.ModeratedBy, &r.ModeratedAt,
	}
}

// Для RETURNING-запросов (без sender_name).
func scanReview(row interface{ Scan(...any) error }, r *Review) error {
	return row.Scan(reviewFields(r)...)
}

func scanReviewWithSender(row interface{ Scan(...any) error }, r *Review) error {
	return row.Scan(append(reviewFields(r), &r.SenderName)...)
}

func (s *pgStore) Create(ctx context.Context, r *Review) (*Review, error) {
	const q = `
		INSERT INTO reviews (key_id, sender_id, title, rating, description, status_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING ` + reviewColumnsRaw

	out := *r
	err := scanReview(s.db.QueryRowContext(ctx, q,
		r.KeyID, r.SenderID, r.Title, r.Rating, r.Description, r.StatusID,
	), &out)
	if err != nil {
		return nil, fmt.Errorf("create review: %w", err)
	}
	return &out, nil
}

func (s *pgStore) GetByID(ctx context.Context, id int64) (*Review, error) {
	const q = `
        SELECT ` + reviewColumnsWithSender + `
        FROM reviews r
        LEFT JOIN users u ON u.id = r.sender_id
        WHERE r.id = $1
    `
	var r Review
	err := scanReviewWithSender(s.db.QueryRowContext(ctx, q, id), &r)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get review: %w", err)
	}
	return &r, nil
}

func (s *pgStore) List(ctx context.Context, f ListFilter) ([]Review, int, error) {
	var (
		conds  []string
		args   []any
		argIdx = 1
	)
	add := func(expr string, val any) {
		conds = append(conds, fmt.Sprintf(expr, argIdx))
		args = append(args, val)
		argIdx++
	}

	if f.StatusID > 0 {
		add("r.status_id = $%d", f.StatusID)
	}
	if f.SenderID > 0 {
		add("r.sender_id = $%d", f.SenderID)
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	countQ := "SELECT count(*) FROM reviews r " + where
	if err := s.db.QueryRowContext(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count reviews: %w", err)
	}

	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	dataQ := fmt.Sprintf(`
        SELECT `+reviewColumnsWithSender+`
        FROM reviews r
        LEFT JOIN users u ON u.id = r.sender_id
        %s
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT $%d OFFSET $%d
    `, where, argIdx, argIdx+1)
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, dataQ, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list reviews: %w", err)
	}
	defer rows.Close()

	var out []Review
	for rows.Next() {
		var r Review
		if err := scanReviewWithSender(rows, &r); err != nil {
			return nil, 0, fmt.Errorf("scan review: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("rows: %w", err)
	}
	return out, total, nil
}

func (s *pgStore) Update(ctx context.Context, r *Review) (*Review, error) {
	const q = `
		UPDATE reviews
		SET title = $1, description = $2
		WHERE id = $3
		RETURNING ` + reviewColumnsRaw

	out := *r
	err := scanReview(s.db.QueryRowContext(ctx, q,
		r.Title, r.Description, r.ID,
	), &out)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update review: %w", err)
	}
	return &out, nil
}

func (s *pgStore) UpdateStatus(ctx context.Context, id, expectedStatusID, newStatusID, actorID int64) (*Review, error) {
	// moderated_* заполняются только при окончательном решении.
	q := `UPDATE reviews SET status_id = $1 WHERE id = $2 AND status_id = $3 RETURNING ` + reviewColumnsRaw
	args := []any{newStatusID, id, expectedStatusID}
	if newStatusID == StatusResolved || newStatusID == StatusRejected {
		q = `UPDATE reviews SET status_id = $1, moderated_at = now(), moderated_by = $4
			WHERE id = $2 AND status_id = $3 RETURNING ` + reviewColumnsRaw
		args = append(args, actorID)
	}

	var out Review
	err := scanReview(s.db.QueryRowContext(ctx, q, args...), &out)
	if errors.Is(err, sql.ErrNoRows) {
		if _, gerr := s.GetByID(ctx, id); errors.Is(gerr, ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, ErrConcurrentModification
	}
	if err != nil {
		return nil, fmt.Errorf("update status: %w", err)
	}
	return &out, nil
}

func (s *pgStore) Delete(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM reviews WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete review: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
