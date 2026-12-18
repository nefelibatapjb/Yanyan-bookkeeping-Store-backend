package service

import (
	"fmt"
	"os"

	"github.com/resend/resend-go/v2"
)

type MailService struct {
	client *resend.Client
	from   string
}

func NewMailService() *MailService {
	apiKey := os.Getenv("RESEND_API_KEY")
	from := os.Getenv("MAIL_FROM")
	if from == "" {
		from = "onboarding@resend.dev"
	}
	return &MailService{
		client: resend.NewClient(apiKey),
		from:   from,
	}
}

// SendInvitationEmail 发送账本邀请邮件（测试模式：只能发给注册 Resend 的邮箱）
func (s *MailService) SendInvitationEmail(toEmail, ledgerName, inviterName, token string) error {
	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = "http://localhost:5173"
	}
	inviteLink := fmt.Sprintf("%s/invite?token=%s", frontendURL, token)

	params := &resend.SendEmailRequest{
		From:    s.from,
		To:      []string{toEmail},
		Subject: fmt.Sprintf("%s 邀请你加入共享账本「%s」", inviterName, ledgerName),
		Html: fmt.Sprintf(`
			<div style="font-family: sans-serif; max-width: 520px; margin: 0 auto; padding: 24px;">
				<h2>📒 共享账本邀请</h2>
				<p><strong>%s</strong> 邀请你一起记录「%s」的收支。</p>
				<p>点击下方按钮加入：</p>
				<a href="%s" style="display:inline-block; padding: 12px 24px; background: #a855f7; color: #fff; text-decoration: none; border-radius: 10px;">接受邀请</a>
				<p style="color:#888; font-size:12px; margin-top:20px;">链接 7 天内有效。如果不是你本人操作，请忽略此邮件。</p>
			</div>
		`, inviterName, ledgerName, inviteLink),
	}

	_, err := s.client.Emails.Send(params)
	return err
}
