CREATE TABLE workspace_invitations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    workspace_id UUID NOT NULL REFERENCES workspaces(id)
        ON DELETE CASCADE,

    email VARCHAR(255) NOT NULL,

    invited_by UUID NOT NULL REFERENCES users(id)
        ON DELETE RESTRICT,

    role VARCHAR(20) NOT NULL
        CHECK (role IN ('admin', 'editor', 'viewer')),

    token_hash BYTEA NOT NULL UNIQUE,

    expires_at TIMESTAMPTZ NOT NULL,

    accepted_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (expires_at > created_at),
    CHECK (accepted_at IS NULL OR accepted_at >= created_at),
    CHECK (revoked_at IS NULL OR revoked_at >= created_at),
    CHECK (accepted_at IS NULL OR revoked_at IS NULL)
);

CREATE UNIQUE INDEX workspace_invitations_pending_email_idx
    ON workspace_invitations (workspace_id, LOWER(email))
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

CREATE INDEX workspace_invitations_workspace_id_idx
    ON workspace_invitations (workspace_id);

CREATE INDEX workspace_invitations_expires_at_idx
    ON workspace_invitations (expires_at);