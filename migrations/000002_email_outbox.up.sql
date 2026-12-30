-- Emails waiting to be sent. A row is deleted after delivery and disappears
-- together with its subscription, so nobody gets an email after unsubscribing.
CREATE TABLE email_outbox (
    id BIGSERIAL PRIMARY KEY,
    subscription_id INT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    kind VARCHAR(20) NOT NULL CHECK (kind IN ('confirmation', 'release')),
    tag VARCHAR(255) NOT NULL DEFAULT '',
    attempts INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (subscription_id, kind, tag)
);

CREATE INDEX email_outbox_next_attempt_idx ON email_outbox (next_attempt_at);
