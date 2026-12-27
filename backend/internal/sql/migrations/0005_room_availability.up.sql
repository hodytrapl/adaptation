BEGIN;

CREATE TABLE room_availability (
    id          BIGINT      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    room_id     BIGINT      NOT NULL REFERENCES map_build(id) ON DELETE CASCADE,

    -- группирует строки одной брони
    booking_id  UUID        NOT NULL DEFAULT gen_random_uuid(),

    start_at    TIMESTAMPTZ NOT NULL,
    end_at      TIMESTAMPTZ NOT NULL,

    status      VARCHAR(20) NOT NULL DEFAULT 'busy',
    booked_by   BIGINT      REFERENCES users(id) ON DELETE SET NULL,
    updated_by  BIGINT      REFERENCES users(id) ON DELETE SET NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT room_availability_status_chk
        CHECK (status IN ('free','busy')),

    CONSTRAINT room_availability_period_chk
        CHECK (end_at > start_at),

    -- не больше 3 часов
    CONSTRAINT room_availability_max_duration_chk
        CHECK (end_at - start_at <= interval '3 hours'),

    -- две активные брони одной комнаты не пересекаются;
    -- status='free' игнорируется — отменённая бронь слот не занимает
    CONSTRAINT room_availability_no_overlap
        EXCLUDE USING gist (
            room_id WITH =,
            tstzrange(start_at, end_at, '[)') WITH &&
        ) WHERE (status = 'busy')
);

CREATE INDEX idx_room_availability_room_period
    ON room_availability (room_id, start_at, end_at);

CREATE INDEX idx_room_availability_booking
    ON room_availability (booking_id);

CREATE INDEX idx_room_availability_busy
    ON room_availability (room_id, start_at, end_at)
    WHERE status = 'busy';

COMMIT;