package reviews

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type pgStore struct {
	db *sql.DB
}

// NewStore — конструктор, который возвращает Store (интерфейс), а не *pgStore.
// Это позволяет тестам подменить хранилище fake-реализацией.
func NewStore(db *sql.DB) Store {
	return &pgStore{db: db}
}

const reviewColumnsRaw = `id, key_id, sender_id, title, description, status_id, created_at, assignee_id, assigned_at, resolved_at, resolved_by`
const reviewColumnsR = `r.id, r.key_id, r.sender_id, r.title, r.description, r.status_id, r.created_at, r.assignee_id, r.assigned_at, r.resolved_at, r.resolved_by`
const reviewColumnsWithSender = reviewColumnsR + `, COALESCE(u.name, '') AS sender_name`

// Для RETURNING-запросов (без sender_name).
func scanReview(row interface{ Scan(...any) error }, r *Review) error {
	var (
		assigneeID sql.NullInt64
		assignedAt sql.NullTime
		resolvedAt sql.NullTime
		resolvedBy sql.NullInt64
	)

	if err := row.Scan(
		&r.ID, &r.KeyID, &r.SenderID,
		&r.Title, &r.Description, &r.StatusID, &r.CreatedAt,
		&assigneeID, &assignedAt,
		&resolvedAt, &resolvedBy,
	); err != nil {
		return err
	}

	if assigneeID.Valid {
		v := assigneeID.Int64
		r.AssigneeID = &v
	} else {
		r.AssigneeID = nil
	}
	if assignedAt.Valid {
		t := assignedAt.Time
		r.AssignedAt = &t
	} else {
		r.AssignedAt = nil
	}
	if resolvedAt.Valid {
		t := resolvedAt.Time
		r.ResolvedAt = &t
	} else {
		r.ResolvedAt = nil
	}
	if resolvedBy.Valid {
		v := resolvedBy.Int64
		r.ResolvedBy = &v
	} else {
		r.ResolvedBy = nil
	}
	return nil
}

func scanReviewWithSender(row interface{ Scan(...any) error }, r *Review) error {
	var (
		assigneeID sql.NullInt64
		assignedAt sql.NullTime
		resolvedAt sql.NullTime
		resolvedBy sql.NullInt64
		senderName sql.NullString
	)

	if err := row.Scan(
		&r.ID, &r.KeyID, &r.SenderID,
		&r.Title, &r.Description, &r.StatusID, &r.CreatedAt,
		&assigneeID, &assignedAt,
		&resolvedAt, &resolvedBy,
		&senderName,
	); err != nil {
		return err
	}

	if assigneeID.Valid {
		v := assigneeID.Int64
		r.AssigneeID = &v
	} else {
		r.AssigneeID = nil
	}
	if assignedAt.Valid {
		t := assignedAt.Time
		r.AssignedAt = &t
	} else {
		r.AssignedAt = nil
	}
	if resolvedAt.Valid {
		t := resolvedAt.Time
		r.ResolvedAt = &t
	} else {
		r.ResolvedAt = nil
	}
	if resolvedBy.Valid {
		v := resolvedBy.Int64
		r.ResolvedBy = &v
	} else {
		r.ResolvedBy = nil
	}
	if senderName.Valid {
		r.SenderName = senderName.String
	} else {
		r.SenderName = ""
	}
	return nil
}

func (s *pgStore) Create(ctx context.Context, r *Review) (*Review, error) {
	const q = `
		INSERT INTO reviews (key_id, sender_id, title, description, status_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING ` + reviewColumnsRaw

	out := *r
	err := scanReview(s.db.QueryRowContext(ctx, q,
		r.KeyID, r.SenderID, r.Title, r.Description, r.StatusID,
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
	var (
		q    string
		args []any
	)
	if newStatusID == StatusResolved || newStatusID == StatusRejected {
		q = `
            UPDATE reviews
            SET status_id   = $1,
                resolved_at = now(),
                resolved_by = $4
            WHERE id = $2 AND status_id = $3
            RETURNING ` + reviewColumnsRaw
		args = []any{newStatusID, id, expectedStatusID, actorID}
	} else {
		q = `
            UPDATE reviews
            SET status_id = $1
            WHERE id = $2 AND status_id = $3
            RETURNING ` + reviewColumnsRaw
		args = []any{newStatusID, id, expectedStatusID}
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

// FindStale — кандидаты на автоперевод new → in_progress.
// Используется cron-воркером (RunStaleWatcher в service.go).
//
// Cutoff считаем в Go и передаём как TIMESTAMPTZ — это надёжнее,
// чем собирать интервал строками в SQL.
func (s *pgStore) FindStale(ctx context.Context, threshold time.Duration) ([]Review, error) {
	cutoff := time.Now().Add(-threshold)
	const q = `
        SELECT ` + reviewColumnsWithSender + `
        FROM reviews r
        LEFT JOIN users u ON u.id = r.sender_id
        WHERE r.status_id = $1
          AND r.created_at < $2
          AND r.notified_at IS NULL
        ORDER BY r.created_at ASC
    `
	rows, err := s.db.QueryContext(ctx, q, StatusNew, cutoff)
	if err != nil {
		return nil, fmt.Errorf("find stale: %w", err)
	}
	defer rows.Close()

	var out []Review
	for rows.Next() {
		var r Review
		if err := scanReviewWithSender(rows, &r); err != nil {
			return nil, fmt.Errorf("scan stale: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *pgStore) GetUserForAssign(ctx context.Context, userID int64) (*UserForAssign, error) {
	const q = `
        SELECT u.id, u.name, r.name
        FROM users u
        JOIN roles r ON r.id = u.role_id
        WHERE u.id = $1
    `
	var u UserForAssign
	err := s.db.QueryRowContext(ctx, q, userID).Scan(&u.ID, &u.Name, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user for assign: %w", err)
	}
	return &u, nil
}

func (s *pgStore) Assign(ctx context.Context, reviewID, moderatorID int64) (*Review, error) {
	// CAS: WHERE id = $1 AND status_id = StatusNew.
	// Если кто-то параллельно перевёл отзыв — RowsAffected = 0 → ErrInvalidStatusChange.
	const q = `
        UPDATE reviews
        SET status_id   = $1,
            assignee_id = $2,
            assigned_at = now(),
            notified_at = NULL
        WHERE id = $3 AND status_id = $4
        RETURNING ` + reviewColumnsRaw
	var out Review
	err := scanReview(s.db.QueryRowContext(ctx, q,
		StatusInProgress, moderatorID, reviewID, StatusNew,
	), &out)
	if errors.Is(err, sql.ErrNoRows) {
		// Либо отзыва нет, либо он не в статусе New.
		// Уточним — но в целях «не давать оракул» можно вернуть 409 в обоих случаях.
		return nil, ErrInvalidStatusChange
	}
	if err != nil {
		return nil, fmt.Errorf("assign review: %w", err)
	}
	return &out, nil
}

func (s *pgStore) ListModerators(ctx context.Context) ([]ModeratorDTO, error) {
	const q = `
        SELECT u.id, COALESCE(u.name, u.login, '') AS name
        FROM users u
        JOIN roles r ON r.id = u.role_id
        WHERE r.name = 'moderator'
        ORDER BY u.name ASC, u.id ASC
    `
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list moderators: %w", err)
	}
	defer rows.Close()

	var out []ModeratorDTO
	for rows.Next() {
		var m ModeratorDTO
		if err := rows.Scan(&m.ID, &m.Name); err != nil {
			return nil, fmt.Errorf("scan moderator: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows: %w", err)
	}
	return out, nil
}
func (s *pgStore) MarkNotified(ctx context.Context, id int64) error {
	const q = `UPDATE reviews SET notified_at = now() WHERE id = $1 AND notified_at IS NULL`
	res, err := s.db.ExecContext(ctx, q, id)
	if err != nil {
		return fmt.Errorf("mark notified: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	return nil
}
