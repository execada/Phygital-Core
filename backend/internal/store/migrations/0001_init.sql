CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE users (
    id                  BIGSERIAL PRIMARY KEY,
    email               CITEXT NOT NULL UNIQUE,
    password_hash       TEXT NOT NULL,
    role                TEXT NOT NULL DEFAULT 'USER' CHECK (role IN ('USER','ADMIN')),
    status              TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','BLOCKED')),
    first_name          TEXT NOT NULL CHECK (char_length(first_name) BETWEEN 1 AND 100),
    last_name           TEXT NOT NULL CHECK (char_length(last_name) BETWEEN 1 AND 100),
    phone               TEXT NOT NULL DEFAULT '',
    telegram            TEXT NOT NULL DEFAULT '',
    birth_date          DATE,
    bio                 TEXT NOT NULL DEFAULT '' CHECK (char_length(bio) <= 2000),
    avatar_url          TEXT NOT NULL DEFAULT '',
    email_verified_at   TIMESTAMPTZ,
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    token_version       INTEGER NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX users_role_idx ON users(role);
CREATE INDEX users_created_idx ON users(created_at);

CREATE TABLE email_codes (
    id          BIGSERIAL PRIMARY KEY,
    email       CITEXT NOT NULL,
    user_id     BIGINT REFERENCES users(id) ON DELETE CASCADE,
    purpose     TEXT NOT NULL CHECK (purpose IN ('verify_email','reset_password')),
    code_hash   TEXT NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    attempts    INTEGER NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX email_codes_lookup_idx ON email_codes(email, purpose, created_at DESC);

CREATE TABLE teams (
    id              BIGSERIAL PRIMARY KEY,
    name            TEXT NOT NULL CHECK (char_length(name) BETWEEN 2 AND 100),
    discipline      TEXT NOT NULL,
    captain_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX teams_discipline_idx ON teams(discipline);
CREATE INDEX teams_created_idx ON teams(created_at);

CREATE TABLE team_members (
    team_id    BIGINT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    discipline TEXT NOT NULL,
    joined_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, user_id),
    UNIQUE (user_id, discipline)
);

ALTER TABLE teams
    ADD CONSTRAINT teams_captain_is_member
    FOREIGN KEY (id, captain_user_id) REFERENCES team_members(team_id, user_id)
    DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE team_invitations (
    id           BIGSERIAL PRIMARY KEY,
    team_id      BIGINT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    sender_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    recipient_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','accepted','declined','cancelled')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    responded_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX invitations_active_idx ON team_invitations(team_id, recipient_id) WHERE status = 'pending';
CREATE INDEX invitations_recipient_idx ON team_invitations(recipient_id, created_at DESC);

CREATE TABLE notifications (
    id             BIGSERIAL PRIMARY KEY,
    user_id        BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type           TEXT NOT NULL CHECK (type IN ('team_invitation','invitation_result','system')),
    title          TEXT NOT NULL,
    message        TEXT NOT NULL,
    invitation_id  BIGINT REFERENCES team_invitations(id) ON DELETE SET NULL,
    application_id BIGINT,
    read_at        TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_idx ON notifications(user_id, read_at, created_at DESC);

CREATE SEQUENCE tournament_public_seq START 1;

CREATE TABLE tournaments (
    id                   BIGSERIAL PRIMARY KEY,
    public_number        TEXT NOT NULL UNIQUE,
    name                 TEXT NOT NULL CHECK (char_length(name) BETWEEN 2 AND 200),
    discipline           TEXT NOT NULL,
    format               TEXT NOT NULL DEFAULT '',
    city                 TEXT NOT NULL,
    venue                TEXT NOT NULL DEFAULT '',
    short_description    TEXT NOT NULL CHECK (char_length(short_description) BETWEEN 1 AND 500),
    description          TEXT NOT NULL DEFAULT '',
    start_at             TIMESTAMPTZ NOT NULL,
    end_at               TIMESTAMPTZ NOT NULL,
    registration_ends_at TIMESTAMPTZ,
    image_url            TEXT NOT NULL DEFAULT '',
    rules                JSONB NOT NULL DEFAULT '[]'::jsonb,
    team_size            INTEGER NOT NULL CHECK (team_size BETWEEN 1 AND 100),
    max_teams            INTEGER NOT NULL CHECK (max_teams >= 0),
    organizer_name       TEXT NOT NULL DEFAULT '',
    organizer_url        TEXT NOT NULL DEFAULT '',
    prize                TEXT NOT NULL DEFAULT '',
    history              TEXT NOT NULL DEFAULT '',
    winner_team_id       BIGINT REFERENCES teams(id) ON DELETE SET NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tournaments_dates CHECK (end_at > start_at)
);
CREATE INDEX tournaments_start_idx ON tournaments(start_at);
CREATE INDEX tournaments_discipline_idx ON tournaments(discipline);

CREATE TABLE tournament_stages (
    tournament_id BIGINT NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL CHECK (position BETWEEN 1 AND 3),
    title         TEXT NOT NULL DEFAULT '',
    description   TEXT NOT NULL DEFAULT '',
    start_at      TIMESTAMPTZ,
    end_at        TIMESTAMPTZ,
    PRIMARY KEY (tournament_id, position)
);

CREATE TABLE tournament_gallery (
    id            BIGSERIAL PRIMARY KEY,
    tournament_id BIGINT NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    url           TEXT NOT NULL,
    position      INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX tournament_gallery_idx ON tournament_gallery(tournament_id, position);

CREATE TABLE tournament_applications (
    id              BIGSERIAL PRIMARY KEY,
    team_id         BIGINT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    tournament_id   BIGINT NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    captain_name    TEXT NOT NULL,
    additional_info TEXT NOT NULL DEFAULT '' CHECK (char_length(additional_info) <= 500),
    status          TEXT NOT NULL DEFAULT 'NEW' CHECK (status IN ('NEW','APPROVED','REJECTED')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at      TIMESTAMPTZ,
    UNIQUE (team_id, tournament_id)
);
CREATE INDEX applications_tournament_idx ON tournament_applications(tournament_id, status);
CREATE INDEX applications_created_idx ON tournament_applications(created_at);

CREATE TABLE feedback (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL CHECK (char_length(name) BETWEEN 2 AND 100),
    email      TEXT NOT NULL CHECK (char_length(email) <= 254),
    topic      TEXT NOT NULL,
    message    TEXT NOT NULL CHECK (char_length(message) BETWEEN 1 AND 2000),
    status     TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new','in_progress','closed')),
    viewed_at  TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX feedback_status_idx ON feedback(status, created_at DESC);
CREATE INDEX feedback_created_idx ON feedback(created_at);

CREATE TABLE admin_logs (
    id          BIGSERIAL PRIMARY KEY,
    admin_id    BIGINT REFERENCES users(id) ON DELETE SET NULL,
    admin_name  TEXT NOT NULL,
    action      TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id   TEXT NOT NULL,
    details     JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip          TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX admin_logs_created_idx ON admin_logs(created_at DESC);

CREATE TABLE analytics_events (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT REFERENCES users(id) ON DELETE SET NULL,
    type       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX analytics_events_created_idx ON analytics_events(created_at);
CREATE INDEX analytics_events_user_idx ON analytics_events(user_id, created_at);
