package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/jwt"
)

type AuthService struct {
	pool      *pgxpool.Pool
	queries   *db.Queries
	jwtSecret string
}

func NewAuthService(pool *pgxpool.Pool, queries *db.Queries, jwtSecret string) *AuthService {
	return &AuthService{
		pool:      pool,
		queries:   queries,
		jwtSecret: jwtSecret,
	}
}

// Register 注册新用户
func (s *AuthService) Register(ctx context.Context, email, password, nickname string) (int64, error) {
	// 1. 检查邮箱是否存在
	_, err := s.queries.GetUserByEmail(ctx, email)
	if err == nil {
		return 0, errors.New("email already exists")
	}

	// 2. 密码哈希
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}

	// 3. 开启数据库事务
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // Commit 后返回 ErrTxDone 属预期

	qtx := s.queries.WithTx(tx)

	// 4. 创建用户
	user, err := qtx.CreateUser(ctx, db.CreateUserParams{
		Email:        email,
		PasswordHash: string(hashedPassword),
		Nickname:     nickname,
	})
	if err != nil {
		return 0, err
	}

	// 【新增】5. 创建默认个人账本
	ledgerID, err := qtx.CreateDefaultLedger(ctx, nickname+"的个人账本")
	if err != nil {
		return 0, err
	}

	// 【新增】6. 将用户加入该账本作为 owner
	err = qtx.AddLedgerMember(ctx, db.AddLedgerMemberParams{
		LedgerID: ledgerID,
		UserID:   user.ID,
		Role:     "owner",
	})
	if err != nil {
		return 0, err
	}

	// 7. 分配默认角色 "user"
	err = qtx.AssignRoleToUser(ctx, db.AssignRoleToUserParams{
		UserID: user.ID,
		Code:   "user",
	})
	if err != nil {
		return 0, err
	}

	// 8. 克隆默认分类（补上 ledger.ID）
	err = qtx.CloneDefaultCategories(ctx, db.CloneDefaultCategoriesParams{
		UserID:   user.ID,
		LedgerID: ledgerID,
	})
	if err != nil {
		return 0, err
	}

	// 9. 克隆默认账户（补上 ledger.ID）
	err = qtx.CloneDefaultAccounts(ctx, db.CloneDefaultAccountsParams{
		UserID:   user.ID,
		LedgerID: ledgerID,
	})
	if err != nil {
		return 0, err
	}

	// 10. 提交事务
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	return user.ID, nil
}

// Login 登录验证并签发 JWT
func (s *AuthService) Login(ctx context.Context, email, password string) (string, error) {
	user, err := s.queries.GetUserByEmail(ctx, email)
	if err != nil {
		return "", errors.New("invalid email or password")
	}

	// 校验密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return "", errors.New("invalid email or password")
	}

	if user.Status != 1 {
		return "", errors.New("account is disabled")
	}

	// 签发 JWT
	return jwt.GenerateToken(user.ID, s.jwtSecret)
}
