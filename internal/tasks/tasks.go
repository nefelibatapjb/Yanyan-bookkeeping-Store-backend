package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/metrics"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/service"
)

const (
	TypeRecurringScan = "recurring:scan"
	TypeInviteEmail   = "email:invite"
)

// —— 邀请邮件任务 ——

type InviteEmailPayload struct {
	To          string `json:"to"`
	LedgerName  string `json:"ledger_name"`
	InviterName string `json:"inviter_name"`
	Token       string `json:"token"`
}

func NewInviteEmailTask(p InviteEmailPayload) (*asynq.Task, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(TypeInviteEmail, b), nil
}

// —— 周期扫描任务（可选 payload，无参数） ——
func NewRecurringScanTask() *asynq.Task {
	return asynq.NewTask(TypeRecurringScan, nil)
}

// —— 任务处理器集合 ——
type Handlers struct {
	Queries *db.Queries
	Mail    *service.MailService
}

func (h *Handlers) Register(mux *asynq.ServeMux) {
	mux.HandleFunc(TypeInviteEmail, h.HandleInviteEmail)
	mux.HandleFunc(TypeRecurringScan, h.HandleRecurringScan)
}

func (h *Handlers) HandleInviteEmail(ctx context.Context, t *asynq.Task) error {
	var p InviteEmailPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		metrics.IncAsynqTask(TypeInviteEmail, "failed")
		return fmt.Errorf("unmarshal invite email payload: %w", err)
	}

	slog.Info("sending invite email via queue", "to", p.To, "ledger", p.LedgerName)
	if h.Mail == nil {
		metrics.IncAsynqTask(TypeInviteEmail, "failed")
		return fmt.Errorf("mail service is not initialized")
	}

	if err := h.Mail.SendInvitationEmail(p.To, p.LedgerName, p.InviterName, p.Token); err != nil {
		metrics.IncAsynqTask(TypeInviteEmail, "failed")
		return err
	}

	metrics.IncAsynqTask(TypeInviteEmail, "success")
	return nil
}

func (h *Handlers) HandleRecurringScan(ctx context.Context, t *asynq.Task) error {
	slog.Info("running recurring scan task")

	today := pgtype.Date{Time: time.Now(), Valid: true}
	rules, err := h.Queries.ListDueRecurringRules(ctx, today)
	if err != nil {
		metrics.IncAsynqTask(TypeRecurringScan, "failed")
		return fmt.Errorf("list due recurring rules: %w", err)
	}

	created := 0
	for _, rule := range rules {
		_, err := h.Queries.CreatePendingTransaction(ctx, db.CreatePendingTransactionParams{
			UserID:       rule.UserID,
			LedgerID:     rule.LedgerID,
			RuleID:       rule.ID,
			Amount:       rule.Amount,
			Note:         rule.Note,
			ExpectedDate: rule.NextTriggerAt,
		})
		if err != nil {
			slog.Error("create pending transaction failed", "rule_id", rule.ID, "error", err)
			continue
		}

		var nextDate time.Time
		currentDate := rule.NextTriggerAt.Time
		switch rule.Frequency {
		case "daily":
			nextDate = currentDate.AddDate(0, 0, 1)
		case "weekly":
			nextDate = currentDate.AddDate(0, 0, 7)
		case "monthly":
			nextDate = currentDate.AddDate(0, 1, 0)
		case "yearly":
			nextDate = currentDate.AddDate(1, 0, 0)
		default:
			nextDate = currentDate.AddDate(0, 1, 0)
		}

		_ = h.Queries.UpdateRecurringNextTrigger(ctx, db.UpdateRecurringNextTriggerParams{
			ID:            rule.ID,
			NextTriggerAt: pgtype.Date{Time: nextDate, Valid: true},
		})
		created++
	}

	slog.Info("recurring scan task done", "rules", len(rules), "created", created)
	metrics.IncAsynqTask(TypeRecurringScan, "success")
	return nil
}
