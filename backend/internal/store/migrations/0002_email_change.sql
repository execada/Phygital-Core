ALTER TABLE email_codes DROP CONSTRAINT IF EXISTS email_codes_purpose_check;
ALTER TABLE email_codes ADD CONSTRAINT email_codes_purpose_check
    CHECK (purpose IN ('verify_email', 'reset_password', 'change_email'));
ALTER TABLE email_codes ADD COLUMN token_version INTEGER;
CREATE INDEX email_codes_change_user_idx ON email_codes (user_id, created_at DESC)
    WHERE purpose = 'change_email';
