CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    email VARCHAR(255) NOT NULL,
    password_hash TEXT NOT NULL,
    display_name VARCHAR(80) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX users_email_unique_idx
    ON users (LOWER(email));


CREATE TABLE workspaces (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(100) NOT NULL,
    created_by UUID NOT NULL REFERENCES users(id)
        ON DELETE RESTRICT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


CREATE TABLE workspace_members (
    workspace_id UUID NOT NULL REFERENCES workspaces(id)
        ON DELETE CASCADE,

    user_id UUID NOT NULL REFERENCES users(id)
        ON DELETE CASCADE,

    role VARCHAR(20) NOT NULL
        CHECK (role IN ('owner', 'admin', 'editor', 'viewer')),

    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (workspace_id, user_id)
);

CREATE UNIQUE INDEX workspace_single_owner_idx
    ON workspace_members (workspace_id)
    WHERE role = 'owner';

CREATE INDEX workspace_members_user_id_idx
    ON workspace_members (user_id);


CREATE TABLE documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    workspace_id UUID NOT NULL REFERENCES workspaces(id)
        ON DELETE CASCADE,

    title VARCHAR(200) NOT NULL,
    content TEXT NOT NULL DEFAULT '',

    version INTEGER NOT NULL DEFAULT 1
        CHECK (version > 0),

    created_by UUID REFERENCES users(id)
        ON DELETE SET NULL,

    updated_by UUID REFERENCES users(id)
        ON DELETE SET NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX documents_workspace_updated_idx
    ON documents (workspace_id, updated_at DESC);
