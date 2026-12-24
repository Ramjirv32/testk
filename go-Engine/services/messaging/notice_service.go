package messaging

import (
	"fmt"
	"html"
	"strings"
)

func simpleShell(title, intro, body, footer string) string {
	return fmt.Sprintf(`
	<html><body style="margin:0;padding:0;background:#f6f7f9;font-family:Arial,Helvetica,sans-serif;color:#111827;">
	<div style="max-width:600px;margin:0 auto;padding:28px 22px;">
	  <div style="background:#ffffff;border:1px solid #e5e7eb;border-bottom:0;border-radius:10px 10px 0 0;padding:20px 26px;">
	    <img src="https://toprankinguniversity.com/images/trulogo2.png" alt="TRU" height="34" style="display:block;height:34px;width:auto;">
	    <div style="font-size:12px;color:#6b7280;margin-top:4px;">Top Ranking University</div>
	  </div>
	  <div style="background:#fff;border:1px solid #e5e7eb;border-top:0;border-radius:0 0 10px 10px;padding:26px;">
	    <h2 style="margin:0 0 10px;font-size:20px;">%s</h2>
	    <p style="margin:0 0 16px;font-size:14px;line-height:1.6;color:#374151;">%s</p>
	    <div style="font-size:14px;line-height:1.6;color:#374151;">%s</div>
	    <p style="margin:22px 0 0;font-size:13px;color:#6b7280;">%s</p>
	    <p style="margin:16px 0 0;font-size:11px;color:#9ca3af;line-height:1.6;">TRU · Top Ranking University · Chennai, India · billing@toprankinguniversity.com</p>
	  </div>
	</div></body></html>`, title, intro, body, footer)
}

// SendTestDecisionEmail tells a student their test request was approved or rejected.
func (e *EmailService) SendTestDecisionEmail(toEmail, name, testLabel string, approved bool, reason string) error {
	if name == "" {
		name = "there"
	}
	if approved {
		body := `<p>You can now start the test from your dashboard. The timer begins when you open it, so make sure you have a quiet 30–60 minutes.</p>`
		return e.sendEmail(toEmail, testLabel+": request approved — TRU",
			simpleShell("Your test request is approved",
				fmt.Sprintf("Hi %s, your request for the <strong>%s</strong> has been approved.", html.EscapeString(name), html.EscapeString(testLabel)),
				body,
				"Good luck! Reply to this email if you need help."))
	}
	reasonText := ""
	if reason != "" {
		reasonText = `<p><strong>Reason:</strong> ` + html.EscapeString(reason) + `</p>`
	}
	return e.sendEmail(toEmail, testLabel+": request update — TRU",
		simpleShell("Your test request was not approved",
			fmt.Sprintf("Hi %s, your request for the <strong>%s</strong> could not be approved at this time.", html.EscapeString(name), html.EscapeString(testLabel)),
			reasonText+`<p>You can submit a new request from your dashboard, or contact support if you think this is a mistake.</p>`,
			"We are happy to help you choose the right assessment."))
}

// SendEnquiryReplyEmail delivers the team's reply to a student enquiry.
func (e *EmailService) SendEnquiryReplyEmail(toEmail, name, subject, reply string) error {
	if name == "" {
		name = "there"
	}
	if subject == "" {
		subject = "your enquiry"
	}
	body := `<div style="background:#f8fafc;border-left:4px solid #10b981;padding:14px 16px;white-space:pre-wrap;">` +
		html.EscapeString(reply) + `</div>`
	return e.sendEmail(toEmail, "Reply to "+subject+" — TRU",
		simpleShell("We replied to your enquiry",
			fmt.Sprintf("Hi %s, our team has replied to %s.", html.EscapeString(name), html.EscapeString(subject)),
			body,
			"You can also see this reply under My Enquiries in your dashboard."))
}

// SendExpiryReminderEmail warns a student before (or when) a plan lapses.
func (e *EmailService) SendExpiryReminderEmail(toEmail, name, planName, endDate string, daysLeft int) error {
	if name == "" {
		name = "there"
	}
	title := "Your plan is ending soon"
	intro := fmt.Sprintf("Hi %s, your <strong>%s</strong> plan ends on <strong>%s</strong> (%d day(s) left).", html.EscapeString(name), html.EscapeString(planName), html.EscapeString(endDate), daysLeft)
	if daysLeft <= 0 {
		title = "Your plan has expired"
		intro = fmt.Sprintf("Hi %s, your <strong>%s</strong> plan expired on <strong>%s</strong>.", html.EscapeString(name), html.EscapeString(planName), html.EscapeString(endDate))
	}
	body := `<p>Renew from Plans &amp; Billing to keep your Find Your Fit allowance and university search limits.</p>`
	return e.sendEmail(toEmail, title+" — TRU",
		simpleShell(title, intro, body, "Your saved surveys and results are never deleted."))
}

// SendWelcomeEmail is sent after the email address is verified.
func (e *EmailService) SendWelcomeEmail(toEmail, name string) error {
	if name == "" {
		name = "there"
	}
	body := `<p>Your account is verified. Here is what you can do next:</p>
	<ul style="padding-left:18px;margin:8px 0;">
	  <li>Take the Find Your Fit survey to shortlist universities</li>
	  <li>Try the MBTI, Cognitive, Psychometric, PESCIO and Behavioral assessments</li>
	  <li>Track your results and download certificates</li>
	</ul>`
	return e.sendEmail(toEmail, "Welcome to TRU",
		simpleShell("Welcome aboard", fmt.Sprintf("Hi %s, your email is verified and your account is ready.", html.EscapeString(name)),
			body, "Reply to this email any time — a real person reads it."))
}

// SendPasswordChangedEmail is a security notice after a password change.
func (e *EmailService) SendPasswordChangedEmail(toEmail, name string) error {
	if name == "" {
		name = "there"
	}
	body := `<p>If you made this change, no action is needed. If you did not, reset your password immediately and contact support.</p>`
	return e.sendEmail(toEmail, "Your password was changed — TRU",
		simpleShell("Password changed", fmt.Sprintf("Hi %s, the password for your account was just changed.", html.EscapeString(name)),
			body, "This is an automated security notice."))
}

// SendTemporaryPasswordEmail delivers an admin-generated temporary password.
// The password is shown once in the admin panel too, so a mail failure never
// locks the user out.
func (e *EmailService) SendTemporaryPasswordEmail(toEmail, name, tempPassword string) error {
	if name == "" {
		name = "there"
	}
	body := fmt.Sprintf(`<p>An administrator generated a temporary password for your account:</p>
	<div style="font-family:monospace;font-size:20px;letter-spacing:1px;background:#f3f4f6;border:1px dashed #9ca3af;border-radius:8px;padding:14px 18px;margin:14px 0;text-align:center;">%s</div>
	<p>Sign in with this password and change it right away. It stays valid until you set a new one.</p>`,
		html.EscapeString(tempPassword))
	return e.sendEmail(toEmail, "Your temporary password — TRU",
		simpleShell("Temporary password",
			fmt.Sprintf("Hi %s, your account password was reset by an administrator.", html.EscapeString(name)),
			body,
			"If you did not request this, contact support immediately."))
}

// SendAdminNewEnquiryEmail notifies the team about a new enquiry.
func (e *EmailService) SendAdminNewEnquiryEmail(toEmail, fromName, fromEmail, phone, subject, message string) error {
	phoneLine := ""
	if trimmed := strings.TrimSpace(phone); trimmed != "" {
		phoneLine = fmt.Sprintf(`<p style="margin:4px 0;"><strong>Phone:</strong> <a href="tel:%s" style="color:#9a3197;">%s</a></p>`,
			html.EscapeString(strings.ReplaceAll(trimmed, " ", "")), html.EscapeString(trimmed))
	} else {
		phoneLine = `<p style="margin:4px 0;"><strong>Phone:</strong> not provided</p>`
	}
	subjectLine := ""
	if trimmed := strings.TrimSpace(subject); trimmed != "" {
		subjectLine = fmt.Sprintf(`<p style="margin:4px 0;"><strong>Subject:</strong> %s</p>`, html.EscapeString(trimmed))
	}
	body := fmt.Sprintf(`<p style="margin:4px 0;"><strong>From:</strong> %s &lt;<a href="mailto:%s" style="color:#9a3197;">%s</a>&gt;</p>%s%s<div style="background:#f8fafc;border-left:4px solid #070642;padding:14px 16px;white-space:pre-wrap;margin-top:12px;">%s</div>`,
		html.EscapeString(fromName), html.EscapeString(fromEmail), html.EscapeString(fromEmail), phoneLine, subjectLine, html.EscapeString(message))
	return e.sendEmail(toEmail, "New enquiry: "+subject,
		simpleShell("New enquiry received", "A new enquiry needs a reply in the admin panel.", body, ""))
}

// SendCustomStudentEmail delivers an admin-authored message to a student.
func (e *EmailService) SendCustomStudentEmail(toEmail, name, subject, message string) error {
	if name == "" {
		name = "there"
	}
	body := `<div style="white-space:pre-wrap;">` + html.EscapeString(message) + `</div>`
	return e.sendEmail(toEmail, subject,
		simpleShell(subject, "Hi "+html.EscapeString(name)+",", body, "Reply to this email to reach the TRU team."))
}
