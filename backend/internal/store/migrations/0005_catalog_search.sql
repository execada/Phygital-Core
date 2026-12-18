-- Support literal substring search in either name order and normalized phone numbers.
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;
CREATE INDEX users_name_search_idx ON users USING gin (lower(first_name || ' ' || last_name) gin_trgm_ops)
    WHERE role='USER' AND status='ACTIVE';
CREATE INDEX users_reverse_name_search_idx ON users USING gin (lower(last_name || ' ' || first_name) gin_trgm_ops)
    WHERE role='USER' AND status='ACTIVE';
CREATE INDEX users_phone_search_idx ON users USING gin (regexp_replace(phone, '[^0-9]', '', 'g') gin_trgm_ops)
    WHERE role='USER' AND status='ACTIVE' AND phone <> '';
CREATE INDEX teams_captain_idx ON teams(captain_user_id);
CREATE INDEX users_page_idx ON users(created_at, id);
CREATE INDEX teams_page_idx ON teams(created_at, id);
CREATE INDEX tournaments_page_idx ON tournaments(start_at, id);
CREATE INDEX applications_page_idx ON tournament_applications(created_at, id);
