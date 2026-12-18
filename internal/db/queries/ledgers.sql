-- name: ListUserLedgers :many
SELECT l.id, l.name, l.type, lm.role
FROM ledgers l
JOIN ledger_members lm ON l.id = lm.ledger_id
WHERE lm.user_id = $1
ORDER BY l.created_at ASC;

-- name: CreateLedger :one
INSERT INTO ledgers (name, type) VALUES ($1, $2) RETURNING *;

-- name: GetLedgerMember :one
SELECT * FROM ledger_members WHERE ledger_id = $1 AND user_id = $2;

-- name: GetLedgerByID :one
SELECT id, name, type, created_at, updated_at FROM ledgers WHERE id = $1;

-- name: CreateInvitation :one
INSERT INTO ledger_invitations (ledger_id, inviter_id, invitee_email, token, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetInvitationByToken :one
SELECT * FROM ledger_invitations WHERE token = $1;

-- name: UpdateInvitationStatus :exec
UPDATE ledger_invitations SET status = $2 WHERE id = $1;

-- name: ListInvitationsByLedger :many
SELECT id, ledger_id, inviter_id, invitee_email, status, expires_at, created_at
FROM ledger_invitations
WHERE ledger_id = $1
ORDER BY created_at DESC;

-- name: ListLedgerMembers :many
SELECT lm.user_id, lm.role, u.nickname, u.email, u.avatar
FROM ledger_members lm
JOIN users u ON u.id = lm.user_id
WHERE lm.ledger_id = $1
ORDER BY lm.joined_at ASC;

-- name: UpdateLedgerMemberRole :exec
UPDATE ledger_members SET role = $3 WHERE ledger_id = $1 AND user_id = $2;

-- name: RemoveLedgerMember :exec
DELETE FROM ledger_members WHERE ledger_id = $1 AND user_id = $2;

-- name: CountLedgerOwners :one
SELECT COUNT(*) FROM ledger_members WHERE ledger_id = $1 AND role = 'owner';