package feedback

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

const feedbackColumnsRaw = `id, key_id, sender_id, title, description, status_id, created_at, assignee_id, assigned_at, resolved_at, resolved_by`
const feedbackColumnsR = `fb.id, fb.key_id, fb.sender_id, fb.title, fb.description, fb.status_id, fb.created_at, fb.assignee_id, fb.assigned_at, fb.resolved_at, fb.resolved_by`
const feedbackColumnsWithSender = feedbackColumnsR + `, COALESCE(u.name, '') AS sender_name`

// Для RETURNING-запросов (без sender_name).
func scanFeedback(row interface{ Scan(...any) error }, f *Feedback) error {
	var (
		assigneeID sql.NullInt64
		assignedAt sql.NullTime
		resolvedAt sql.NullTime
		resolvedBy sql.NullInt64
	)

	if err := row.Scan(
		&f.ID, &f.KeyID, &f.SenderID,
		&f.Title, &f.Description, &f.StatusID, &f.CreatedAt,
		&assigneeID, &assignedAt,
		&resolvedAt, &resolvedBy,
	); err != nil {
		return err
	}

	if assigneeID.Valid {
		v := assigneeID.Int64
		f.AssigneeID = &v
	} else {
		f.AssigneeID = nil
	}
	if assignedAt.Valid {
		t := assignedAt.Time
		f.AssignedAt = &t
	} else {
		f.AssignedAt = nil
	}
	if resolvedAt.Valid {
		t := resolvedAt.Time
		f.ResolvedAt = &t
	} else {
		f.ResolvedAt = nil
	}
	if resolvedBy.Valid {
		v := resolvedBy.Int64
		f.ResolvedBy = &v
	} else {
		f.ResolvedBy = nil
	}
	return nil
}

func scanFeedbackWithSender(row interface{ Scan(...any) error }, f *Feedback) error {
	var (
		assigneeID sql.NullInt64
		assignedAt sql.NullTime
		resolvedAt sql.NullTime
		resolvedBy sql.NullInt64
		senderName sql.NullString
	)

	if err := row.Scan(
		&f.ID, &f.KeyID, &f.SenderID,
		&f.Title, &f.Description, &f.StatusID, &f.CreatedAt,
		&assigneeID, &assignedAt,
		&resolvedAt, &resolvedBy,
		&senderName,
	); err != nil {
		return err
	}

	if assigneeID.Valid {
		v := assigneeID.Int64
		f.AssigneeID = &v
	} else {
		f.AssigneeID = nil
	}
	if assignedAt.Valid {
		t := assignedAt.Time
		f.AssignedAt = &t
	} else {
		f.AssignedAt = nil
	}
	if resolvedAt.Valid {
		t := resolvedAt.Time
		f.ResolvedAt = &t
	} else {
		f.ResolvedAt = nil
	}
	if resolvedBy.Valid {
		v := resolvedBy.Int64
		f.ResolvedBy = &v
	} else {
		f.ResolvedBy = nil
	}
	if senderName.Valid {
		f.SenderName = senderName.String
	} else {
		f.SenderName = ""
	}
	return nil
}

func (s *pgStore) Create(ctx context.Context, f *Feedback) (*Feedback, error) {
	const q = `
		INSERT INTO feedbacks (key_id, sender_id, title, description, status_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING ` + feedbackColumnsRaw

	out := *f
	err := scanFeedback(s.db.QueryRowContext(ctx, q,
		f.KeyID, f.SenderID, f.Title, f.Description, f.StatusID,
	), &out)
	if err != nil {
		return nil, fmt.Errorf("create feedback: %w", err)
	}
	return &out, nil
}

func (s *pgStore) GetByID(ctx context.Context, id int64) (*Feedback, error) {
	const q = `
        SELECT ` + feedbackColumnsWithSender + `
        FROM feedbacks fb
        LEFT JOIN users u ON u.id = fb.sender_id
        WHERE fb.id = $1
    `
	var f Feedback
	err := scanFeedbackWithSender(s.db.QueryRowContext(ctx, q, id), &f)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get feedback: %w", err)
	}
	return &f, nil
}

func (s *pgStore) List(ctx context.Context, f ListFilter) ([]Feedback, int, error) {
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
		add("fb.status_id = $%d", f.StatusID)
	}
	if f.SenderID > 0 {
		add("fb.sender_id = $%d", f.SenderID)
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	countQ := "SELECT count(*) FROM feedbacks fb " + where
	if err := s.db.QueryRowContext(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count feedbacks: %w", err)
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
        SELECT `+feedbackColumnsWithSender+`
        FROM feedbacks fb
        LEFT JOIN users u ON u.id = fb.sender_id
        %s
        ORDER BY fb.created_at DESC, fb.id DESC
        LIMIT $%d OFFSET $%d
    `, where, argIdx, argIdx+1)
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, dataQ, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list feedbacks: %w", err)
	}
	defer rows.Close()

	var out []Feedback
	for rows.Next() {
		var f Feedback
		if err := scanFeedbackWithSender(rows, &f); err != nil {
			return nil, 0, fmt.Errorf("scan feedback: %w", err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("rows: %w", err)
	}
	return out, total, nil
}

func (s *pgStore) Update(ctx context.Context, f *Feedback) (*Feedback, error) {
	const q = `
		UPDATE feedbacks
		SET title = $1, description = $2
		WHERE id = $3
		RETURNING ` + feedbackColumnsRaw

	out := *f
	err := scanFeedback(s.db.QueryRowContext(ctx, q,
		f.Title, f.Description, f.ID,
	), &out)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update feedback: %w", err)
	}
	return &out, nil
}

func (s *pgStore) UpdateStatus(ctx context.Context, id, expectedStatusID, newStatusID, actorID int64) (*Feedback, error) {
	var (
		q    string
		args []any
	)
	if newStatusID == StatusResolved || newStatusID == StatusRejected {
		q = `
            UPDATE feedbacks
            SET status_id   = $1,
                resolved_at = now(),
                resolved_by = $4
            WHERE id = $2 AND status_id = $3
            RETURNING ` + feedbackColumnsRaw
		args = []any{newStatusID, id, expectedStatusID, actorID}
	} else {
		q = `
            UPDATE feedbacks
            SET status_id = $1
            WHERE id = $2 AND status_id = $3
            RETURNING ` + feedbackColumnsRaw
		args = []any{newStatusID, id, expectedStatusID}
	}

	var out Feedback
	err := scanFeedback(s.db.QueryRowContext(ctx, q, args...), &out)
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
	res, err := s.db.ExecContext(ctx, `DELETE FROM feedbacks WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete feedback: %w", err)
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
func (s *pgStore) FindStale(ctx context.Context, threshold time.Duration) ([]Feedback, error) {
	cutoff := time.Now().Add(-threshold)
	const q = `
        SELECT ` + feedbackColumnsWithSender + `
        FROM feedbacks fb
        LEFT JOIN users u ON u.id = fb.sender_id
        WHERE fb.status_id = $1
          AND fb.created_at < $2
          AND fb.notified_at IS NULL
        ORDER BY fb.created_at ASC
    `
	rows, err := s.db.QueryContext(ctx, q, StatusNew, cutoff)
	if err != nil {
		return nil, fmt.Errorf("find stale: %w", err)
	}
	defer rows.Close()

	var out []Feedback
	for rows.Next() {
		var f Feedback
		if err := scanFeedbackWithSender(rows, &f); err != nil {
			return nil, fmt.Errorf("scan stale: %w", err)
		}
		out = append(out, f)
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

func (s *pgStore) Assign(ctx context.Context, feedbackID, moderatorID int64) (*Feedback, error) {
	// CAS: WHERE id = $1 AND status_id = StatusNew.
	// Если кто-то параллельно перевёл предложение — RowsAffected = 0 → ErrInvalidStatusChange.
	const q = `
        UPDATE feedbacks
        SET status_id   = $1,
            assignee_id = $2,
            assigned_at = now(),
            notified_at = NULL
        WHERE id = $3 AND status_id = $4
        RETURNING ` + feedbackColumnsRaw
	var out Feedback
	err := scanFeedback(s.db.QueryRowContext(ctx, q,
		StatusInProgress, moderatorID, feedbackID, StatusNew,
	), &out)
	if errors.Is(err, sql.ErrNoRows) {
		// Либо предложения нет, либо оно не в статусе New.
		// Уточним — но в целях «не давать оракул» можно вернуть 409 в обоих случаях.
		return nil, ErrInvalidStatusChange
	}
	if err != nil {
		return nil, fmt.Errorf("assign feedback: %w", err)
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
	const q = `UPDATE feedbacks SET notified_at = now() WHERE id = $1 AND notified_at IS NULL`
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
