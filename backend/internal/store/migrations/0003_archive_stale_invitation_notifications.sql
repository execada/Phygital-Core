UPDATE notifications n
SET read_at = now()
WHERE n.type = 'team_invitation' AND n.read_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM team_invitations i
                  WHERE i.id = n.invitation_id AND i.recipient_id = n.user_id
                    AND i.status = 'pending');
