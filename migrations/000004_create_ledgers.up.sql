-- ============================================================
-- 1. 账本表 (Ledgers)
-- ============================================================
CREATE TABLE ledgers (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL,
    type        TEXT NOT NULL DEFAULT 'personal' CHECK (type IN ('personal', 'family', 'team')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================================
-- 2. 账本成员表 (Ledger Members)
-- 用于关联用户和账本，并定义该用户在该账本下的角色
-- ============================================================
CREATE TABLE ledger_members (
    ledger_id   BIGINT NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role        TEXT NOT NULL DEFAULT 'owner' CHECK (role IN ('owner', 'editor', 'viewer')),
    joined_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (ledger_id, user_id)
);

-- ============================================================
-- 3. 账本邀请表 (Ledger Invitations)
-- ============================================================
CREATE TABLE ledger_invitations (
    id            BIGSERIAL PRIMARY KEY,
    ledger_id     BIGINT NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    inviter_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    invitee_email TEXT NOT NULL,
    token         TEXT UNIQUE NOT NULL, 
    -- 核心修改：加上 rejected 状态
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'rejected', 'expired')),
    expires_at    TIMESTAMPTZ NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 索引：方便查询某个邮箱收到的待处理邀请
CREATE INDEX idx_invitations_email ON ledger_invitations(invitee_email, status);

-- 索引：方便查询某个用户参与的所有账本
CREATE INDEX idx_ledger_members_user ON ledger_members(user_id);