-- The database of one creature's mind (ADR 0028). It has a login of its own
-- that cannot read the world's.

-- A life, by the world and the creature it belongs to.
CREATE TABLE lives (
    life     text        PRIMARY KEY,
    begun_at timestamptz NOT NULL DEFAULT now()
);

-- Every input its mind took since the last save, one line each.
CREATE TABLE life_inputs (
    life text   NOT NULL REFERENCES lives (life),
    n    bigint NOT NULL CHECK (n > 0),
    line bytea  NOT NULL,
    PRIMARY KEY (life, n)
);

-- The inputs before that, packed and kept for good: the record of the life.
-- Its mind has no way to read it.
CREATE TABLE life_chapters (
    life   text   NOT NULL REFERENCES lives (life),
    after  bigint NOT NULL CHECK (after >= 0),
    until  bigint NOT NULL CHECK (until > after),
    packed bytea  NOT NULL,
    PRIMARY KEY (life, after)
);

-- The whole mind after n inputs. The newest two are kept.
CREATE TABLE life_saves (
    life text   NOT NULL REFERENCES lives (life),
    n    bigint NOT NULL CHECK (n > 0),
    mind bytea  NOT NULL,
    PRIMARY KEY (life, n)
);

-- What its thoughts cost. charged is what counts against the limits: the most
-- a request can cost while it is open, and what it did cost once that is known.
CREATE TABLE spending (
    request_id   text        PRIMARY KEY,
    creature_id  text        NOT NULL,
    period_start timestamptz NOT NULL,
    created_at   timestamptz NOT NULL,
    trial        text        NOT NULL DEFAULT '',
    mode         text        NOT NULL CHECK (mode IN ('judgement', 'small_thought', 'deep_thought')),
    model        text        NOT NULL,
    max_input    bigint      NOT NULL CHECK (max_input > 0),
    max_output   bigint      NOT NULL CHECK (max_output >= 0),
    reserved     bigint      NOT NULL CHECK (reserved >= 0),
    state        text        NOT NULL CHECK (state IN ('reserved', 'settled', 'released')),
    charged      bigint      NOT NULL CHECK (charged >= 0),
    input        bigint      NOT NULL DEFAULT 0,
    cached       bigint      NOT NULL DEFAULT 0,
    cache_write  bigint      NOT NULL DEFAULT 0,
    output       bigint      NOT NULL DEFAULT 0,
    reasoning    bigint      NOT NULL DEFAULT 0,
    latency_ms   bigint      NOT NULL DEFAULT 0
);
CREATE INDEX spending_period ON spending (period_start, created_at);
CREATE INDEX spending_trial ON spending (trial) WHERE trial <> '';
