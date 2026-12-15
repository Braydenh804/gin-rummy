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
    seat1_player_id INTEGER NOT NULL REFERENCES players(id)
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

-- The private snapshot JSON for the one hand in progress.
-- This column holds both hands and the stock order. Do not send it.
CREATE TABLE IF NOT EXISTS live_hand (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    play_session_id INTEGER NOT NULL REFERENCES play_sessions(id),
    snapshot TEXT NOT NULL
);
