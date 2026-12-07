ALTER TABLE team_members DROP CONSTRAINT team_members_user_id_discipline_key;
CREATE INDEX team_members_user_id_idx ON team_members(user_id);

ALTER TABLE team_invitations ADD COLUMN kind TEXT NOT NULL DEFAULT 'invitation'
    CHECK (kind IN ('invitation', 'join_request'));
DROP INDEX invitations_active_idx;
CREATE UNIQUE INDEX invitations_active_idx ON team_invitations
    (team_id, (CASE WHEN kind = 'join_request' THEN sender_id ELSE recipient_id END))
    WHERE status = 'pending';

-- Keep the submitted roster independent of later changes to the team.
CREATE TABLE tournament_application_members (
    application_id BIGINT NOT NULL REFERENCES tournament_applications(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    PRIMARY KEY (application_id, user_id)
);
INSERT INTO tournament_application_members (application_id, user_id)
SELECT a.id, m.user_id
FROM tournament_applications a JOIN team_members m ON m.team_id=a.team_id;
