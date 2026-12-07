-- 0001_foundation: durable semantics established in Wave 0A.
-- Owner after 0A: Wave 1B (internal/store). Add new migrations; never edit applied ones.

-- Durable semantic event log. seq is gapless per world and assigned inside the
-- same transaction that commits the state change it describes.
CREATE TABLE world_events (
    world_id         text        NOT NULL,
    seq              bigint      NOT NULL CHECK (seq >= 1),
    tick             bigint      NOT NULL CHECK (tick >= 0),
    sim_millis       bigint      NOT NULL CHECK (sim_millis >= 0),
    wall_time        timestamptz NOT NULL,
    event_type       text        NOT NULL,
    correlation_id   text,
    event            jsonb       NOT NULL, -- full WorldEvent contract
    PRIMARY KEY (world_id, seq)
);
CREATE INDEX world_events_correlation ON world_events (world_id, correlation_id) WHERE correlation_id IS NOT NULL;

-- Accepted, rejected and completed commands. The primary key is the
-- idempotency key: a duplicate command ID returns the stored outcome.
CREATE TABLE commands (
    command_id       text        PRIMARY KEY,
    world_id         text        NOT NULL,
    creature_id      text        NOT NULL,
    status           text        NOT NULL CHECK (status IN ('requested','accepted','running','completed','failed','cancelled','rejected')),
    submitted_tick   bigint      NOT NULL,
    updated_tick     bigint      NOT NULL,
    command          jsonb       NOT NULL, -- ActionCommand contract
    outcome          jsonb       NOT NULL  -- latest ActionOutcome contract
);
CREATE INDEX commands_open ON commands (world_id, creature_id) WHERE status IN ('accepted','running');

-- Atomic world checkpoints (state, RNG, pending commands). event_cursor is the
-- last seq whose effects the checkpoint includes; restart resumes here.
CREATE TABLE checkpoints (
    world_id         text        NOT NULL,
    tick             bigint      NOT NULL CHECK (tick >= 0),
    event_cursor     bigint      NOT NULL CHECK (event_cursor >= 0),
    created_at       timestamptz NOT NULL DEFAULT now(),
    format_version   integer     NOT NULL,
    state            bytea       NOT NULL,
    PRIMARY KEY (world_id, tick)
);

-- Credit periods; the row is locked to serialize reservations in a period.
CREATE TABLE usage_periods (
    period_start     timestamptz PRIMARY KEY
);

-- Usage ledger. charged_microdollars is what currently counts against the
-- budget: the reserved amount while reserved or expired, the priced usage once
-- settled, zero once released.
CREATE TABLE usage_reservations (
    reservation_id          text        PRIMARY KEY,
    period_start            timestamptz NOT NULL REFERENCES usage_periods (period_start),
    created_at              timestamptz NOT NULL,
    expires_at              timestamptz NOT NULL,
    request_id              text        NOT NULL,
    creature_id             text        NOT NULL,
    mode                    text        NOT NULL CHECK (mode IN ('deliberation','reflection')),
    model                   text        NOT NULL,
    max_attempts            bigint      NOT NULL CHECK (max_attempts BETWEEN 1 AND 3),
    max_input_tokens        bigint      NOT NULL CHECK (max_input_tokens > 0),
    max_output_tokens       bigint      NOT NULL CHECK (max_output_tokens > 0),
    reserved_microdollars   bigint      NOT NULL CHECK (reserved_microdollars >= 0),
    state                   text        NOT NULL CHECK (state IN ('reserved','settled','released','expired')),
    charged_microdollars    bigint      NOT NULL CHECK (charged_microdollars >= 0),
    settled_at              timestamptz,
    input_tokens            bigint      NOT NULL DEFAULT 0,
    cached_input_tokens     bigint      NOT NULL DEFAULT 0,
    cache_write_input_tokens bigint     NOT NULL DEFAULT 0,
    output_tokens           bigint      NOT NULL DEFAULT 0,
    reasoning_tokens        bigint      NOT NULL DEFAULT 0,
    unreported_attempts     bigint      NOT NULL DEFAULT 0
);
CREATE INDEX usage_reservations_period ON usage_reservations (period_start, created_at);
CREATE INDEX usage_reservations_open ON usage_reservations (expires_at) WHERE state = 'reserved';
