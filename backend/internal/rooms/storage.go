package rooms

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound             = errors.New("rooms: not found")
	ErrAvailabilityNotFound = errors.New("rooms: availability not set")
)

// Store — контракт хранилища (для подмены в тестах).
type Store interface {
	Create(ctx context.Context, r *Room) (*Room, error)
	GetByID(ctx context.Context, id int64) (*Room, error)
	List(ctx context.Context, f ListFilter) ([]Room, int, error)
	Update(ctx context.Context, r *Room) (*Room, error)
	Delete(ctx context.Context, id int64) error

	GetAvailability(ctx context.Context, roomID int64, date time.Time) (*Availability, error)
	SetAvailability(ctx context.Context, roomID int64, date time.Time, status AvailabilityStatus, updatedBy int64) (*Availability, error)
	Book(ctx context.Context, roomID int64, startAt, endAt time.Time, bookedBy int64) (*Booking, error)
	GetBooking(ctx context.Context, roomID int64, bookingID string) (*Booking, error)
	CancelBooking(ctx context.Context, roomID int64, bookingID string, updatedBy int64) (*Booking, error)
}

type pgStore struct{ db *sql.DB }

func NewStore(db *sql.DB) Store { return &pgStore{db: db} }

// roomColumns: POINT → lon/lat через array-подписи (без PostGIS).
const roomColumns = `
	id, number, floor, building,
	coordinates[0]::float8 AS lon,
	coordinates[1]::float8 AS lat,
	description, created_at
`

func scanRoom(row interface{ Scan(dest ...any) error }, r *Room) error {
	return row.Scan(
		&r.ID, &r.Number, &r.Floor, &r.Building,
		&r.Longitude, &r.Latitude,
		&r.Description, &r.CreatedAt,
	)
}

func (s *pgStore) Create(ctx context.Context, r *Room) (*Room, error) {
	const q = `
		INSERT INTO map_build (number, floor, building, coordinates, description)
		VALUES ($1, $2, $3, point($4, $5), $6)
		RETURNING ` + roomColumns

	out := *r
	if err := scanRoom(s.db.QueryRowContext(ctx, q,
		r.Number, r.Floor, r.Building, r.Longitude, r.Latitude, r.Description,
	), &out); err != nil {
		return nil, fmt.Errorf("create room: %w", err)
	}
	return &out, nil
}

func (s *pgStore) GetByID(ctx context.Context, id int64) (*Room, error) {
	const q = `SELECT ` + roomColumns + ` FROM map_build WHERE id = $1`
	var r Room
	err := scanRoom(s.db.QueryRowContext(ctx, q, id), &r)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get room: %w", err)
	}
	return &r, nil
}

func (s *pgStore) List(ctx context.Context, f ListFilter) ([]Room, int, error) {
	var (
		conds  []string
		args   []any
		argIdx = 1
	)
	if f.Building != "" {
		conds = append(conds, fmt.Sprintf("building = $%d", argIdx))
		args = append(args, f.Building)
		argIdx++
	}
	if f.Floor != nil {
		conds = append(conds, fmt.Sprintf("floor = $%d", argIdx))
		args = append(args, *f.Floor)
		argIdx++
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM map_build "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count rooms: %w", err)
	}

	limit := f.Limit
	if limit <= 0 || limit > 500 { // карта обычно тянет всё здание разом
		limit = 100
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	dataQ := fmt.Sprintf(`
		SELECT `+roomColumns+`
		FROM map_build %s
		ORDER BY building, floor, number, id
		LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, dataQ, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list rooms: %w", err)
	}
	defer rows.Close()

	out := make([]Room, 0, limit)
	for rows.Next() {
		var r Room
		if err := scanRoom(rows, &r); err != nil {
			return nil, 0, fmt.Errorf("scan room: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("rows: %w", err)
	}
	return out, total, nil
}

func (s *pgStore) Update(ctx context.Context, r *Room) (*Room, error) {
	const q = `
		UPDATE map_build
		SET number = $1, floor = $2, building = $3,
		    coordinates = point($4, $5), description = $6
		WHERE id = $7
		RETURNING ` + roomColumns

	out := *r
	err := scanRoom(s.db.QueryRowContext(ctx, q,
		r.Number, r.Floor, r.Building, r.Longitude, r.Latitude, r.Description, r.ID,
	), &out)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update room: %w", err)
	}
	return &out, nil
}

func (s *pgStore) Delete(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM map_build WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete room: %w", err)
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

// GetAvailability возвращает активные брони комнаты на указанную дату.
func (s *pgStore) GetAvailability(ctx context.Context, roomID int64, date time.Time) (*Availability, error) {
	start := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	const q = `
		SELECT booking_id::text, room_id, start_at, end_at, status,
		       booked_by, updated_by, updated_at
		FROM room_availability
		WHERE room_id = $1 AND status = 'busy'
		  AND tstzrange(start_at, end_at, '[)') && tstzrange($2, $3, '[)')
		ORDER BY start_at
	`
	rows, err := s.db.QueryContext(ctx, q, roomID, start, end)
	if err != nil {
		return nil, fmt.Errorf("get availability: %w", err)
	}
	defer rows.Close()

	a := &Availability{RoomID: roomID, Date: date.Format("2006-01-02"), Status: StatusFree,
		UpdatedAt: time.Now()}
	a.Bookings = make([]Booking, 0)
	for rows.Next() {
		var b Booking
		var bookedBy, updatedBy sql.NullInt64
		if err := rows.Scan(&b.BookingID, &b.RoomID, &b.StartAt, &b.EndAt, &b.Status,
			&bookedBy, &updatedBy, &b.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan availability: %w", err)
		}
		if bookedBy.Valid {
			b.BookedBy = &bookedBy.Int64
		}
		if updatedBy.Valid {
			b.UpdatedBy = &updatedBy.Int64
		}
		a.Bookings = append(a.Bookings, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("availability rows: %w", err)
	}
	if len(a.Bookings) > 0 {
		a.Status = StatusBusy
		a.UpdatedAt = a.Bookings[len(a.Bookings)-1].UpdatedAt
	}
	return a, nil
}

// SetAvailability оставлен для совместимости старого PATCH-контракта.
func (s *pgStore) SetAvailability(ctx context.Context, roomID int64, date time.Time, status AvailabilityStatus, updatedBy int64) (*Availability, error) {
	if status == StatusFree {
		_, err := s.db.ExecContext(ctx, `
			UPDATE room_availability
			SET status = 'free', updated_by = NULLIF($2, 0), updated_at = now()
			WHERE room_id = $1 AND status = 'busy'
			  AND start_at >= $3 AND start_at < $4
		`, roomID, updatedBy, date, date.Add(24*time.Hour))
		if err != nil {
			return nil, fmt.Errorf("set availability free: %w", err)
		}
	} else {
		const q = `
			INSERT INTO room_availability
				(room_id, start_at, end_at, status, booked_by, updated_by)
			VALUES ($1, $2, $3, 'busy', NULLIF($4, 0), NULLIF($4, 0))
		`
		if _, err := s.db.ExecContext(ctx, q,
			roomID, date.Add(9*time.Hour), date.Add(10*time.Hour), updatedBy); err != nil {
			return nil, fmt.Errorf("set availability busy: %w", err)
		}
	}
	return s.GetAvailability(ctx, roomID, date)
}

func (s *pgStore) Book(ctx context.Context, roomID int64, startAt, endAt time.Time, bookedBy int64) (*Booking, error) {
	const q = `
		INSERT INTO room_availability
			(room_id, start_at, end_at, status, booked_by, updated_by)
		VALUES ($1, $2, $3, 'busy', $4, $4)
		RETURNING booking_id::text, room_id, start_at, end_at, status, booked_by, updated_by, updated_at
	`
	var b Booking
	var booked, updated sql.NullInt64
	err := s.db.QueryRowContext(ctx, q, roomID, startAt, endAt, bookedBy).
		Scan(&b.BookingID, &b.RoomID, &b.StartAt, &b.EndAt, &b.Status,
			&booked, &updated, &b.UpdatedAt)
	if err != nil {
		var pgErr interface{ SQLState() string }
		if errors.As(err, &pgErr) && pgErr.SQLState() == "23P01" {
			return nil, ErrBookingConflict
		}
		if isSQLState(err, "23514") {
			return nil, ErrInvalidBooking
		}
		return nil, fmt.Errorf("book room: %w", err)
	}
	if booked.Valid {
		b.BookedBy = &booked.Int64
	}
	if updated.Valid {
		b.UpdatedBy = &updated.Int64
	}
	return &b, nil
}

func (s *pgStore) GetBooking(ctx context.Context, roomID int64, bookingID string) (*Booking, error) {
	const q = `
		SELECT booking_id::text, room_id, start_at, end_at, status,
		       booked_by, updated_by, updated_at
		FROM room_availability
		WHERE room_id = $1 AND booking_id::text = $2
	`
	var b Booking
	var booked, updated sql.NullInt64
	err := s.db.QueryRowContext(ctx, q, roomID, bookingID).
		Scan(&b.BookingID, &b.RoomID, &b.StartAt, &b.EndAt, &b.Status,
			&booked, &updated, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBookingNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get booking: %w", err)
	}
	if booked.Valid {
		b.BookedBy = &booked.Int64
	}
	if updated.Valid {
		b.UpdatedBy = &updated.Int64
	}
	return &b, nil
}

func (s *pgStore) CancelBooking(ctx context.Context, roomID int64, bookingID string, updatedBy int64) (*Booking, error) {
	const q = `
		UPDATE room_availability
		SET status = 'free', updated_by = $3, updated_at = now()
		WHERE room_id = $1 AND booking_id::text = $2 AND status = 'busy'
		RETURNING booking_id::text, room_id, start_at, end_at, status,
		          booked_by, updated_by, updated_at
	`
	var b Booking
	var booked, updated sql.NullInt64
	err := s.db.QueryRowContext(ctx, q, roomID, bookingID, updatedBy).
		Scan(&b.BookingID, &b.RoomID, &b.StartAt, &b.EndAt, &b.Status,
			&booked, &updated, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBookingNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("cancel booking: %w", err)
	}
	if booked.Valid {
		b.BookedBy = &booked.Int64
	}
	if updated.Valid {
		b.UpdatedBy = &updated.Int64
	}
	return &b, nil
}

func isSQLState(err error, state string) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == state
}
