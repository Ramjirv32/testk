package messaging

import (
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"

	"gobackend/utils"

	"gopkg.in/gomail.v2"
)

type EmailService struct {
	SMTPHost     string
	SMTPPort     int
	SMTPEmail    string
	SMTPPassword string
}

func NewEmailService() *EmailService {
	smtpHost := os.Getenv("SMTP_HOST")
	smtpEmail := os.Getenv("SMTP_EMAIL")
	smtpPassword := os.Getenv("SMTP_PASSWORD")

	if smtpHost == "" || smtpEmail == "" || smtpPassword == "" {
		fmt.Printf(" Email configuration incomplete:\n")
		fmt.Printf("   SMTP_HOST: %s\n", smtpHost)
		fmt.Printf("   SMTP_EMAIL: %s\n", smtpEmail)
		fmt.Printf("   SMTP_PASSWORD: %s\n", maskPassword(smtpPassword))
	} else {
		fmt.Printf(" Email service configured: %s (%s)\n", smtpEmail, smtpHost)
	}

	return &EmailService{
		SMTPHost:     smtpHost,
		SMTPPort:     587,
		SMTPEmail:    smtpEmail,
		SMTPPassword: smtpPassword,
	}
}

func maskPassword(password string) string {
	if password == "" {
		return "[EMPTY]"
	}
	if len(password) <= 4 {
		return "****"
	}
	return password[:2] + "****" + password[len(password)-2:]
}

func (e *EmailService) SendVerificationEmail(toEmail, token string) error {
	verificationLink := fmt.Sprintf("%s/verify-email?token=%s", frontendBaseURL(), token)

	subject := "Verify your email — TRU"
	body := fmt.Sprintf(`
		<html>
		<body style="font-family: Arial, sans-serif; line-height: 1.6; color: #333;">
			<div style="max-width: 600px; margin: 0 auto; padding: 20px; border: 1px solid #ddd; border-radius: 10px;">
				<h2 style="color: #070642;">Welcome to TRU!</h2>
				<p>Thank you for signing up. Please verify your email address by clicking the button below:</p>
				<div style="text-align: center; margin: 30px 0;">
					<a href="%s" style="background-color: #070642; color: white; padding: 12px 30px; text-decoration: none; border-radius: 5px; display: inline-block;">
						Verify Email
					</a>
				</div>
				<p>Or copy and paste this link into your browser:</p>
				<p style="word-break: break-all; color: #666;">%s</p>
				<hr style="margin: 30px 0; border: none; border-top: 1px solid #ddd;">
				<p style="font-size: 12px; color: #999;">
					If you didn't create an account, please ignore this email.
				</p>
			</div>
		</body>
		</html>
	`, verificationLink, verificationLink)

	return e.sendEmail(toEmail, subject, body)
}

func (e *EmailService) SendAdminActivationEmail(toEmail, token string) error {
	activationLink := frontendBaseURL() + "/reset-password?token=" + url.QueryEscape(token)
	escapedLink := html.EscapeString(activationLink)
	subject := "Your Administrator Account Invitation"
	body := fmt.Sprintf(`
		<html>
		<body style="font-family: Arial, sans-serif; line-height: 1.6; color: #333;">
			<div style="max-width: 600px; margin: 0 auto; padding: 20px; border: 1px solid #ddd; border-radius: 10px;">
				<h2 style="color: #070642;">Administrator account invitation</h2>
				<p>Your administrator account is ready. Use the secure link below to set your password and activate your account.</p>
				<div style="text-align: center; margin: 30px 0;">
					<a href="%s" style="background-color: #070642; color: white; padding: 12px 30px; text-decoration: none; border-radius: 5px; display: inline-block;">Set password</a>
				</div>
				<p>This one-time link expires in 24 hours.</p>
				<p style="word-break: break-all; color: #666;">%s</p>
			</div>
		</body>
		</html>
	`, escapedLink, escapedLink)
	return e.sendEmail(toEmail, subject, body)
}

func (e *EmailService) SendPasswordResetEmail(toEmail, token string) error {
	resetLink := html.EscapeString(frontendBaseURL() + "/reset-password?token=" + url.QueryEscape(token))

	subject := "Reset your password — TRU"
	body := fmt.Sprintf(`
		<html>
		<body style="font-family: Arial, sans-serif; line-height: 1.6; color: #333;">
			<div style="max-width: 600px; margin: 0 auto; padding: 20px; border: 1px solid #ddd; border-radius: 10px;">
				<h2 style="color: #070642;">Password Reset Request</h2>
				<p>We received a request to reset your password. Click the button below to create a new password:</p>
				<div style="text-align: center; margin: 30px 0;">
					<a href="%s" style="background-color: #070642; color: white; padding: 12px 30px; text-decoration: none; border-radius: 5px; display: inline-block;">
						Reset Password
					</a>
				</div>
				<p>Or copy and paste this link into your browser:</p>
				<p style="word-break: break-all; color: #666;">%s</p>
				<p>This link will expire in 10 minutes.</p>
				<hr style="margin: 30px 0; border: none; border-top: 1px solid #ddd;">
				<p style="font-size: 12px; color: #999;">
					If you didn't request a password reset, please ignore this email.
				</p>
			</div>
		</body>
		</html>
	`, resetLink, resetLink)

	return e.sendEmail(toEmail, subject, body)
}

func frontendBaseURL() string { return utils.PublicBaseURL() }

func (e *EmailService) sendEmail(to, subject, htmlBody string) error {
	// SMTP settings are read fresh on every send. EmailService instances are
	// often constructed in package-level variables that initialize before
	// main() loads .env with godotenv, so a constructor-time snapshot would be
	// permanently empty and every email would silently fail.
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		host = e.SMTPHost
	}
	port := 587
	if raw := os.Getenv("SMTP_PORT"); raw != "" {
		if parsed, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && parsed > 0 {
			port = parsed
		}
	} else if e.SMTPPort > 0 {
		port = e.SMTPPort
	}
	from := os.Getenv("SMTP_EMAIL")
	if from == "" {
		from = e.SMTPEmail
	}
	password := os.Getenv("SMTP_PASSWORD")
	if password == "" {
		password = e.SMTPPassword
	}
	if host == "" || from == "" || password == "" {
		return errors.New("email service is not configured (SMTP_HOST, SMTP_EMAIL or SMTP_PASSWORD missing)")
	}

	m := gomail.NewMessage()
	m.SetHeader("From", senderHeader(from))
	m.SetHeader("To", to)
	if replyTo := strings.TrimSpace(os.Getenv("SMTP_REPLY_TO")); replyTo != "" {
		m.SetHeader("Reply-To", replyTo)
	} else {
		m.SetHeader("Reply-To", "billing@toprankinguniversity.com")
	}
	m.SetHeader("Subject", subject)
	m.SetBody("text/html", htmlBody)

	d := gomail.NewDialer(host, port, from, password)

	if err := d.DialAndSend(m); err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}

	return nil
}

// ---------------------------------------------------------------------------
// Billing emails (invoice + receipt + credit note)
// ---------------------------------------------------------------------------

func (e *EmailService) billingShell(title, intro, rows, footer string) string {
	return fmt.Sprintf(`
		<html><body style="margin:0;padding:0;background:#f6f7f9;font-family:Arial,Helvetica,sans-serif;color:#111827;">
		<div style="max-width:600px;margin:0 auto;padding:28px 22px;">
		  <div style="background:#111827;color:#fff;border-radius:10px 10px 0 0;padding:22px 26px;">
		    <img src="https://toprankinguniversity.com/images/trulogo-white.png" alt="TRU" height="28" style="display:block;height:28px;width:auto;">
		    <div style="font-size:12px;color:#cbd5e1;margin-top:8px;">Top Ranking University · Billing &amp; payments</div>
		  </div>
		  <div style="background:#fff;border:1px solid #e5e7eb;border-top:0;border-radius:0 0 10px 10px;padding:26px;">
		    <h2 style="margin:0 0 10px;font-size:20px;color:#111827;">%s</h2>
		    <p style="margin:0 0 18px;font-size:14px;line-height:1.6;color:#374151;">%s</p>
		    <table style="width:100%%;border-collapse:collapse;font-size:14px;">%s</table>
		    <p style="margin:22px 0 0;font-size:13px;line-height:1.6;color:#6b7280;">%s</p>
		  </div>
		  <p style="text-align:center;font-size:11px;color:#9ca3af;margin:16px 0 0;line-height:1.6;">
		    This is a system-generated email. Please keep the attached document for your records.<br>
		    TRU · Top Ranking University · Chennai, India · billing@toprankinguniversity.com
		  </p>
		</div></body></html>`, title, intro, rows, footer)
}

func billingRow(label, value string, strong bool) string {
	weight := "400"
	if strong {
		weight = "700"
	}
	return fmt.Sprintf(`<tr>
		<td style="padding:8px 0;border-bottom:1px solid #f1f5f9;color:#6b7280;">%s</td>
		<td style="padding:8px 0;border-bottom:1px solid #f1f5f9;text-align:right;font-weight:%s;">%s</td>
	</tr>`, html.EscapeString(label), weight, html.EscapeString(value))
}

func (e *EmailService) sendEmailWithAttachments(to, subject, htmlBody string, attachments map[string][]byte) error {
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		host = e.SMTPHost
	}
	port := 587
	if raw := os.Getenv("SMTP_PORT"); raw != "" {
		if parsed, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && parsed > 0 {
			port = parsed
		}
	} else if e.SMTPPort > 0 {
		port = e.SMTPPort
	}
	from := os.Getenv("SMTP_EMAIL")
	if from == "" {
		from = e.SMTPEmail
	}
	password := os.Getenv("SMTP_PASSWORD")
	if password == "" {
		password = e.SMTPPassword
	}
	if host == "" || from == "" || password == "" {
		return errors.New("email service is not configured (SMTP_HOST, SMTP_EMAIL or SMTP_PASSWORD missing)")
	}

	m := gomail.NewMessage()
	m.SetHeader("From", senderHeader(from))
	m.SetHeader("To", to)
	if replyTo := strings.TrimSpace(os.Getenv("SMTP_REPLY_TO")); replyTo != "" {
		m.SetHeader("Reply-To", replyTo)
	} else {
		m.SetHeader("Reply-To", "billing@toprankinguniversity.com")
	}
	m.SetHeader("Subject", subject)
	m.SetBody("text/html", htmlBody)
	for name, data := range attachments {
		payload := data
		m.Attach(name,
			gomail.SetHeader(map[string][]string{"Content-Type": {"application/pdf"}}),
			gomail.SetCopyFunc(func(w io.Writer) error {
				_, err := w.Write(payload)
				return err
			}),
		)
	}

	d := gomail.NewDialer(host, port, from, password)
	if err := d.DialAndSend(m); err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}
	return nil
}

// SendPaymentReceiptEmail sends the invoice and receipt PDFs for a paid order.
func (e *EmailService) SendPaymentReceiptEmail(toEmail, name, invoiceNo, receiptNo, plan, amount string, invoicePDF, receiptPDF []byte) error {
	if name == "" {
		name = "there"
	}
	rows := billingRow("Invoice number", invoiceNo, false) +
		billingRow("Receipt number", receiptNo, false) +
		billingRow("Plan", plan, false) +
		billingRow("Amount paid", amount, true)
	body := e.billingShell(
		"Payment received",
		fmt.Sprintf("Hi %s, we have received your payment. Your invoice and receipt are attached to this email.", html.EscapeString(name)),
		rows,
		"Need help with this payment? Reply to this email and our team will assist you.",
	)
	return e.sendEmailWithAttachments(toEmail, "Payment receipt "+receiptNo+" — TRU", body,
		map[string][]byte{
			"Invoice-" + safeFileName(invoiceNo) + ".pdf": invoicePDF,
			"Receipt-" + safeFileName(receiptNo) + ".pdf": receiptPDF,
		})
}

// SendCreditNoteEmail sends a refund credit note.
func (e *EmailService) SendCreditNoteEmail(toEmail, name, creditNo, amount, reason string, pdf []byte) error {
	if name == "" {
		name = "there"
	}
	if strings.TrimSpace(reason) == "" {
		reason = "Subscription refund"
	}
	rows := billingRow("Credit note", creditNo, false) +
		billingRow("Reason", reason, false) +
		billingRow("Amount credited", amount, true)
	body := e.billingShell(
		"Refund processed",
		fmt.Sprintf("Hi %s, a refund has been processed for your subscription. The credit note is attached.", html.EscapeString(name)),
		rows,
		"Depending on your bank, the amount may take 5–7 business days to appear.",
	)
	return e.sendEmailWithAttachments(toEmail, "Credit note "+creditNo+" — TRU", body,
		map[string][]byte{"CreditNote-" + safeFileName(creditNo) + ".pdf": pdf})
}

func safeFileName(v string) string {
	v = strings.ReplaceAll(v, "/", "-")
	v = strings.ReplaceAll(v, "\\", "-")
	v = strings.ReplaceAll(v, " ", "")
	return v
}

// senderHeader adds a display name to the SMTP envelope address.
func senderHeader(email string) string {
	email = strings.TrimSpace(email)
	name := strings.TrimSpace(os.Getenv("SMTP_FROM_NAME"))
	if name == "" {
		name = "TRU"
	}
	if strings.Contains(email, "<") {
		return email
	}
	return fmt.Sprintf("%s <%s>", name, email)
}
