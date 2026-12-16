-- House rummy schema.
-- A login session is the cookie that proves which player a browser is.
-- A play session is one sitting of many hands.
-- Lifetime score is players.opening_total plus the sum of hand_scores.net.
-- opening_total is prior in-person play. Hands do not update it.

CREATE TABLE IF NOT EXISTS players (
    id INTEGER PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at TEXT NOT NULL,
    opening_total INTEGER NOT NULL DEFAULT 0,
    prefs TEXT NOT NULL DEFAULT ''
);

-- Setup creates two players and then closes. The trigger is the backstop.
CREATE TRIGGER IF NOT EXISTS players_max_two
BEFORE INSERT ON players
WHEN (SELECT COUNT(*) FROM players) >= 2
BEGIN
    SELECT RAISE(ABORT, 'only two players');
END;

CREATE TABLE IF NOT EXISTS login_sessions (
    id INTEGER PRIMARY KEY,
    player_id INTEGER NOT NULL REFERENCES players(id),
    token_hash TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS login_sessions_player ON login_sessions(player_id);

CREATE TABLE IF NOT EXISTS play_sessions (
    id INTEGER PRIMARY KEY,
    started_at TEXT NOT NULL,
    ended_at TEXT,
    seat0_player_id INTEGER NOT NULL REFERENCES players(id),
    seat1_player_id INTEGER NOT NULL REFERENCES players(id),
    -- 1 when the sitting was entered on the history page.
    -- Its hand nets count toward lifetime and do not change opening_total.
    in_person INTEGER NOT NULL DEFAULT 0,
    -- house_rummy, five_crowns, or phase_10. Lifetime uses house_rummy only.
    game_key TEXT NOT NULL DEFAULT 'house_rummy',
    -- Round number or phase progress for Five Crowns and Phase 10.
    state TEXT NOT NULL DEFAULT ''
);

-- At most one sitting is open. Ended rows store a timestamp, so the
-- indexed expression is NULL for them and they do not collide.
CREATE UNIQUE INDEX IF NOT EXISTS play_sessions_one_open
ON play_sessions((CASE WHEN ended_at IS NULL THEN 1 ELSE NULL END));

CREATE TABLE IF NOT EXISTS hands (
    id INTEGER PRIMARY KEY,
    play_session_id INTEGER NOT NULL REFERENCES play_sessions(id),
    ended TEXT NOT NULL CHECK (ended IN ('went_out', 'stalemate')),
    went_out_player_id INTEGER REFERENCES players(id),
    dealer_player_id INTEGER NOT NULL REFERENCES players(id),
    finished_at TEXT NOT NULL,
    CHECK (
        (ended = 'went_out' AND went_out_player_id IS NOT NULL)
        OR (ended = 'stalemate' AND went_out_player_id IS NULL)
    )
);

CREATE INDEX IF NOT EXISTS hands_play_session ON hands(play_session_id);

-- net is laid points minus deadwood and may be negative.
-- The draw and turn counts are the hand summary. They are not points.
CREATE TABLE IF NOT EXISTS hand_scores (
    hand_id INTEGER NOT NULL REFERENCES hands(id),
    player_id INTEGER NOT NULL REFERENCES players(id),
    laid_points INTEGER NOT NULL CHECK (laid_points >= 0),
    deadwood INTEGER NOT NULL CHECK (deadwood >= 0),
    net INTEGER NOT NULL CHECK (net = laid_points - deadwood),
    stock_draws INTEGER NOT NULL DEFAULT 0 CHECK (stock_draws >= 0),
    discard_draws INTEGER NOT NULL DEFAULT 0 CHECK (discard_draws >= 0),
    discard_cards INTEGER NOT NULL DEFAULT 0 CHECK (discard_cards >= 0),
    playable_discards INTEGER NOT NULL DEFAULT 0 CHECK (playable_discards >= 0),
    turns INTEGER NOT NULL DEFAULT 0 CHECK (turns >= 0),
    PRIMARY KEY (hand_id, player_id)
);

CREATE INDEX IF NOT EXISTS hand_scores_player ON hand_scores(player_id);

-- A table is the joinable seat list for one game.
-- One non-closed table at a time. Drop game_tables_one_open when
-- more than one table can be open. play_session_id stays null until
-- the first hand is dealt. Seat 0 is the host. Seat 1 is the joiner.
CREATE TABLE IF NOT EXISTS game_tables (
    id INTEGER PRIMARY KEY,
    game_key TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('open', 'seating', 'playing', 'between', 'closed')),
    host_player_id INTEGER NOT NULL REFERENCES players(id),
    dealer_player_id INTEGER REFERENCES players(id),
    play_session_id INTEGER REFERENCES play_sessions(id),
    created_at TEXT NOT NULL,
    closed_at TEXT
);

CREATE UNIQUE INDEX IF NOT EXISTS game_tables_one_open
ON game_tables((CASE WHEN status != 'closed' THEN 1 ELSE NULL END));

CREATE TABLE IF NOT EXISTS game_table_seats (
    table_id INTEGER NOT NULL REFERENCES game_tables(id),
    player_id INTEGER NOT NULL REFERENCES players(id),
    seat_index INTEGER NOT NULL CHECK (seat_index >= 0),
    ready INTEGER NOT NULL DEFAULT 0 CHECK (ready IN (0, 1)),
    joined_at TEXT NOT NULL,
    PRIMARY KEY (table_id, player_id),
    UNIQUE (table_id, seat_index)
);

-- The private snapshot JSON for the one hand in progress.
-- This column holds both hands and the stock order. Do not send it.
CREATE TABLE IF NOT EXISTS live_hand (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    play_session_id INTEGER NOT NULL REFERENCES play_sessions(id),
    game_key TEXT NOT NULL DEFAULT 'house_rummy',
    snapshot TEXT NOT NULL
);

-- One finished round of Five Crowns or Phase 10.
-- These points are not House Rummy nets and do not change a lifetime total.
CREATE TABLE IF NOT EXISTS rounds (
    id INTEGER PRIMARY KEY,
    play_session_id INTEGER NOT NULL REFERENCES play_sessions(id),
    round_no INTEGER NOT NULL,
    dealer_player_id INTEGER NOT NULL REFERENCES players(id),
    went_out_player_id INTEGER REFERENCES players(id),
    finished_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS rounds_play_session ON rounds(play_session_id);

CREATE TABLE IF NOT EXISTS round_scores (
    round_id INTEGER NOT NULL REFERENCES rounds(id),
    player_id INTEGER NOT NULL REFERENCES players(id),
    points INTEGER NOT NULL CHECK (points >= 0),
    PRIMARY KEY (round_id, player_id)
);
