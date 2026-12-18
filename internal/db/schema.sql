-- ============================================================
-- 1. 用户与 RBAC
-- ============================================================

CREATE TABLE users (
    id                BIGSERIAL PRIMARY KEY,
    email             TEXT UNIQUE NOT NULL,
    password_hash     TEXT NOT NULL,
    nickname          TEXT NOT NULL,
    avatar            TEXT,
    status            SMALLINT NOT NULL DEFAULT 1,
    email_verified_at TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE roles (
    id          BIGSERIAL PRIMARY KEY,
    code        TEXT UNIQUE NOT NULL,
    name        TEXT NOT NULL,
    description TEXT
);

CREATE TABLE permissions (
    id          BIGSERIAL PRIMARY KEY,
    code        TEXT UNIQUE NOT NULL,
    description TEXT
);

CREATE TABLE user_roles (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE role_permissions (
    role_id       BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id BIGINT NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

-- ============================================================
-- 2. 账户
-- ============================================================

CREATE TABLE accounts (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id),
    ledger_id   BIGINT NOT NULL REFERENCES ledgers(id),
    name        TEXT NOT NULL,
    type        TEXT NOT NULL DEFAULT 'cash'
                CHECK (type IN ('cash','bank','credit_card','alipay','wechat','investment','other')),
    balance     BIGINT NOT NULL DEFAULT 0,
    currency    TEXT NOT NULL DEFAULT 'CNY',
    is_active   BOOLEAN NOT NULL DEFAULT true,
    deleted_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(user_id, name)
);
CREATE INDEX idx_accounts_user ON accounts(user_id) WHERE deleted_at IS NULL;

-- ============================================================
-- 3. 分类（支持父子层级）
-- ============================================================

CREATE TABLE categories (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id),
    ledger_id   BIGINT NOT NULL REFERENCES ledgers(id),
    parent_id   BIGINT REFERENCES categories(id) ON DELETE SET NULL,
    name        TEXT NOT NULL,
    type        TEXT NOT NULL CHECK (type IN ('income','expense')),
    sort_order  INT NOT NULL DEFAULT 0,
    deleted_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(user_id, name, type, parent_id)
);
CREATE INDEX idx_categories_user_type ON categories(user_id, type) WHERE deleted_at IS NULL;

-- ============================================================
-- 4. 交易流水（含退款冲正 + 手续费）
-- ============================================================

CREATE TABLE transactions (
    id                BIGSERIAL PRIMARY KEY,
    user_id           BIGINT NOT NULL REFERENCES users(id),
    ledger_id         BIGINT NOT NULL REFERENCES ledgers(id),
    type              TEXT NOT NULL CHECK (type IN ('income','expense','transfer')),

    account_id        BIGINT REFERENCES accounts(id),
    from_account_id   BIGINT REFERENCES accounts(id),
    to_account_id     BIGINT REFERENCES accounts(id),

    category_id       BIGINT REFERENCES categories(id),
    amount            BIGINT NOT NULL CHECK (amount > 0),
    fee_amount        BIGINT NOT NULL DEFAULT 0 CHECK (fee_amount >= 0),
    note              TEXT,
    transacted_at     DATE NOT NULL,
    reconciled_at     TIMESTAMPTZ,
    reversal_of_id    BIGINT REFERENCES transactions(id),
    deleted_at        TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_transaction_accounts CHECK (
        (type IN ('income','expense') AND account_id IS NOT NULL
         AND from_account_id IS NULL AND to_account_id IS NULL)
        OR
        (type = 'transfer' AND account_id IS NULL
         AND from_account_id IS NOT NULL AND to_account_id IS NOT NULL
         AND from_account_id <> to_account_id)
    )
);
CREATE INDEX idx_transactions_user_date ON transactions(user_id, transacted_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_transactions_category ON transactions(category_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_transactions_reversal ON transactions(reversal_of_id) WHERE reversal_of_id IS NOT NULL;

-- ============================================================
-- 5. 标签
-- ============================================================

CREATE TABLE tags (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id),
    ledger_id  BIGINT NOT NULL REFERENCES ledgers(id),
    name       TEXT NOT NULL,
    color      TEXT,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(user_id, name)
);
CREATE INDEX idx_tags_user ON tags(user_id) WHERE deleted_at IS NULL;

CREATE TABLE transaction_tags (
    transaction_id BIGINT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    tag_id         BIGINT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (transaction_id, tag_id)
);

-- ============================================================
-- 6. 预算
-- ============================================================

CREATE TABLE budgets (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id),
    ledger_id   BIGINT NOT NULL REFERENCES ledgers(id),
    category_id BIGINT REFERENCES categories(id),
    amount      BIGINT NOT NULL,
    period      TEXT NOT NULL CHECK (period IN ('monthly','yearly')),
    start_date  DATE NOT NULL,
    end_date    DATE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_budgets_user_period ON budgets(user_id, period, start_date);

-- ============================================================
-- 7. 周期支出（待确认机制）
-- ============================================================

CREATE TABLE recurring_rules (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES users(id),
    ledger_id       BIGINT NOT NULL REFERENCES ledgers(id),
    account_id      BIGINT NOT NULL REFERENCES accounts(id),
    category_id     BIGINT NOT NULL REFERENCES categories(id),
    amount          BIGINT NOT NULL,
    note            TEXT,
    frequency       TEXT NOT NULL CHECK (frequency IN ('daily','weekly','monthly','yearly')),
    next_trigger_at DATE NOT NULL,
    active          BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE pending_transactions (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES users(id),
    ledger_id     BIGINT NOT NULL REFERENCES ledgers(id),
    rule_id       BIGINT NOT NULL REFERENCES recurring_rules(id),
    amount        BIGINT NOT NULL,
    note          TEXT,
    expected_date DATE NOT NULL,
    status        TEXT NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending','confirmed','skipped')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_pending_user_status ON pending_transactions(user_id, status) WHERE status = 'pending';

-- ============================================================
-- 9. 账本表 (Ledgers)
-- ============================================================
CREATE TABLE ledgers (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL,
    type        TEXT NOT NULL DEFAULT 'personal' CHECK (type IN ('personal', 'family', 'team')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================================
-- 10. 账本成员表 (Ledger Members)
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
-- 11. 账本邀请表 (Ledger Invitations)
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