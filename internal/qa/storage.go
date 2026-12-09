package qa

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

var (
	ErrNotFound         = errors.New("qa: not found")
	ErrAlreadyAnswered  = errors.New("qa: already answered")
	ErrNotAnswered      = errors.New("qa: question is not answered")
	ErrNotInFAQ         = errors.New("qa: question is not in faq")
	ErrCategoryNotFound = errors.New("qa: category not found")
	ErrCategoryExists   = errors.New("qa: category already exists")
	ErrCategoryInUse    = errors.New("qa: category is used by faq")
)

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

// pgCode достаёт SQLSTATE и из lib/pq, и из pgx (оба умеют SQLState()).
func pgCode(err error) string {
	var s interface{ SQLState() string }
	if errors.As(err, &s) {
		return s.SQLState()
	}
	var pe *pq.Error
	if errors.As(err, &pe) {
		return string(pe.Code)
	}
	return ""
}

// Store — контракт хранилища.
type Store interface {
	// Вопросы
	Create(ctx context.Context, q *QA) (*QA, error)
	// GetMine — вопрос только если он принадлежит senderID, иначе ErrNotFound.
	GetMine(ctx context.Context, id, senderID int64) (*QA, error)
	ListBySender(ctx context.Context, senderID int64, limit, offset int) ([]QA, int, error)
	AdminList(ctx context.Context, f AdminFilter) ([]QA, int, error)
	// Answer — атомарно: ответить можно один раз (иначе ErrAlreadyAnswered).
	Answer(ctx context.Context, id int64, answer string, now time.Time) (*QA, error)

	// Категории
	CreateCategory(ctx context.Context, name string) (*Category, error)
	UpdateCategory(ctx context.Context, id int64, name string) (*Category, error)
	DeleteCategory(ctx context.Context, id int64) error
	ListCategories(ctx context.Context) ([]Category, error)

	// FAQ
	// AddToFAQ — upsert по question_id; только для отвеченных вопросов.
	AddToFAQ(ctx context.Context, questionID, categoryID int64) (*FAQItem, error)
	RemoveFromFAQ(ctx context.Context, questionID int64) error
	ListFAQ(ctx context.Context, f FAQFilter) ([]FAQItem, int, error)
}

type pgStore struct{ db *sql.DB }

func NewStore(db *sql.DB) Store { return &pgStore{db: db} }

type rowScanner interface{ Scan(dest ...any) error }

const qaColumns = `id, key_id, sender_id, content, answer, answered_at, created_at`

// answer и answered_at nullable: database/sql сканирует NULL в **string / **time.Time как nil.
func scanQA(row rowScanner, q *QA) error {
	return row.Scan(&q.ID, &q.KeyID, &q.SenderID, &q.Content, &q.Answer, &q.AnsweredAt, &q.CreatedAt)
}

// ---- вопросы ----

func (s *pgStore) Create(ctx context.Context, q *QA) (*QA, error) {
	const sqlq = `
		INSERT INTO qa_a (key_id, sender_id, content)
		VALUES ($1, $2, $3)
		RETURNING ` + qaColumns

	var out QA
	if err := scanQA(s.db.QueryRowContext(ctx, sqlq, q.KeyID, q.SenderID, q.Content), &out); err != nil {
		return nil, fmt.Errorf("create qa: %w", err)
	}
	return &out, nil
}

func (s *pgStore) GetMine(ctx context.Context, id, senderID int64) (*QA, error) {
	const sqlq = `SELECT ` + qaColumns + ` FROM qa_a WHERE id = $1 AND sender_id = $2`
	var out QA
	err := scanQA(s.db.QueryRowContext(ctx, sqlq, id, senderID), &out)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get qa: %w", err)
	}
	return &out, nil
}

func (s *pgStore) ListBySender(ctx context.Context, senderID int64, limit, offset int) ([]QA, int, error) {
	return s.listQA(ctx, "WHERE sender_id = $1", []any{senderID}, limit, offset)
}

func (s *pgStore) AdminList(ctx context.Context, f AdminFilter) ([]QA, int, error) {
	where := ""
	if f.Answered != nil {
		if *f.Answered {
			where = "WHERE answer IS NOT NULL"
		} else {
			where = "WHERE answer IS NULL"
		}
	}
	return s.listQA(ctx, where, nil, f.Limit, f.Offset)
}

func (s *pgStore) listQA(ctx context.Context, where string, args []any, limit, offset int) ([]QA, int, error) {
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM qa_a "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count qa: %w", err)
	}

	limit, offset = normalizePaging(limit, offset)
	n := len(args)
	sqlq := fmt.Sprintf(`
		SELECT %s FROM qa_a %s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d OFFSET $%d`, qaColumns, where, n+1, n+2)

	rows, err := s.db.QueryContext(ctx, sqlq, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list qa: %w", err)
	}
	defer rows.Close()

	out := make([]QA, 0, limit)
	for rows.Next() {
		var q QA
		if err := scanQA(rows, &q); err != nil {
			return nil, 0, fmt.Errorf("scan qa: %w", err)
		}
		out = append(out, q)
	}
	return out, total, rows.Err()
}

func (s *pgStore) Answer(ctx context.Context, id int64, answer string, now time.Time) (*QA, error) {
	const sqlq = `
		UPDATE qa_a
		SET answer = $1, answered_at = $2
		WHERE id = $3 AND answer IS NULL
		RETURNING ` + qaColumns

	var out QA
	err := scanQA(s.db.QueryRowContext(ctx, sqlq, answer, now, id), &out)
	if errors.Is(err, sql.ErrNoRows) {
		// Либо вопроса нет, либо на него уже ответили.
		if exists, exErr := s.questionExists(ctx, id); exErr != nil {
			return nil, exErr
		} else if exists {
			return nil, ErrAlreadyAnswered
		}
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("answer qa: %w", err)
	}
	return &out, nil
}

func (s *pgStore) questionExists(ctx context.Context, id int64) (bool, error) {
	var ok bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM qa_a WHERE id = $1)`, id).Scan(&ok); err != nil {
		return false, fmt.Errorf("check qa exists: %w", err)
	}
	return ok, nil
}

// ---- категории ----

func (s *pgStore) CreateCategory(ctx context.Context, name string) (*Category, error) {
	const sqlq = `INSERT INTO question_categories (name) VALUES ($1) RETURNING id, name, created_at`
	var c Category
	err := s.db.QueryRowContext(ctx, sqlq, name).Scan(&c.ID, &c.Name, &c.CreatedAt)
	if pgCode(err) == pgUniqueViolation {
		return nil, ErrCategoryExists
	}
	if err != nil {
		return nil, fmt.Errorf("create category: %w", err)
	}
	return &c, nil
}

func (s *pgStore) UpdateCategory(ctx context.Context, id int64, name string) (*Category, error) {
	const sqlq = `UPDATE question_categories SET name = $1 WHERE id = $2 RETURNING id, name, created_at`
	var c Category
	err := s.db.QueryRowContext(ctx, sqlq, name, id).Scan(&c.ID, &c.Name, &c.CreatedAt)
	if pgCode(err) == pgUniqueViolation {
		return nil, ErrCategoryExists
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCategoryNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update category: %w", err)
	}
	return &c, nil
}

func (s *pgStore) DeleteCategory(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM question_categories WHERE id = $1`, id)
	if pgCode(err) == pgForeignKeyViolation {
		return ErrCategoryInUse
	}
	if err != nil {
		return fmt.Errorf("delete category: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCategoryNotFound
	}
	return nil
}

func (s *pgStore) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, created_at FROM question_categories ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()

	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---- FAQ ----

func (s *pgStore) AddToFAQ(ctx context.Context, questionID, categoryID int64) (*FAQItem, error) {
	// INSERT ... SELECT вставит строку только если вопрос существует И отвечен.
	// ON CONFLICT: вопрос уже в FAQ → просто меняем категорию (перенос).
	const sqlq = `
		WITH up AS (
			INSERT INTO faq (question_id, category_id)
			SELECT id, $2::bigint FROM qa_a WHERE id = $1 AND answer IS NOT NULL
			ON CONFLICT (question_id) DO UPDATE SET category_id = EXCLUDED.category_id
			RETURNING id, question_id, category_id, created_at
		)
		SELECT up.id, up.question_id, up.category_id, qa_a.content, COALESCE(qa_a.answer, ''), up.created_at
		FROM up JOIN qa_a ON qa_a.id = up.question_id`

	var it FAQItem
	err := s.db.QueryRowContext(ctx, sqlq, questionID, categoryID).Scan(
		&it.ID, &it.QuestionID, &it.CategoryID, &it.Content, &it.Answer, &it.CreatedAt)
	if pgCode(err) == pgForeignKeyViolation {
		return nil, ErrCategoryNotFound
	}
	if errors.Is(err, sql.ErrNoRows) {
		exists, exErr := s.questionExists(ctx, questionID)
		if exErr != nil {
			return nil, exErr
		}
		if exists {
			return nil, ErrNotAnswered
		}
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("add to faq: %w", err)
	}
	return &it, nil
}

func (s *pgStore) RemoveFromFAQ(ctx context.Context, questionID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM faq WHERE question_id = $1`, questionID)
	if err != nil {
		return fmt.Errorf("remove from faq: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotInFAQ
	}
	return nil
}

func (s *pgStore) ListFAQ(ctx context.Context, f FAQFilter) ([]FAQItem, int, error) {
	where := ""
	args := []any{}
	if f.CategoryID > 0 {
		where = "WHERE f.category_id = $1"
		args = append(args, f.CategoryID)
	}

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM faq f "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count faq: %w", err)
	}

	limit, offset := normalizePaging(f.Limit, f.Offset)
	n := len(args)
	sqlq := fmt.Sprintf(`
		SELECT f.id, f.question_id, f.category_id, q.content, COALESCE(q.answer, ''), f.created_at
		FROM faq f JOIN qa_a q ON q.id = f.question_id
		%s
		ORDER BY f.created_at DESC, f.id DESC
		LIMIT $%d OFFSET $%d`, where, n+1, n+2)

	rows, err := s.db.QueryContext(ctx, sqlq, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list faq: %w", err)
	}
	defer rows.Close()

	out := make([]FAQItem, 0, limit)
	for rows.Next() {
		var it FAQItem
		if err := rows.Scan(&it.ID, &it.QuestionID, &it.CategoryID, &it.Content, &it.Answer, &it.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan faq: %w", err)
		}
		out = append(out, it)
	}
	return out, total, rows.Err()
}
