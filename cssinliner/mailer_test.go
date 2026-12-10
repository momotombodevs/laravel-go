package cssinliner_test

import (
	"context"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/notification"

	"github.com/momotombodevs/laravel-go/cssinliner"
)

func TestTheMailerInlinesTheCSSOfEachEmailAndPassesItOn(t *testing.T) {
	t.Parallel()
	box := new(outbox)
	client := newApp(t, box)

	send(t, client, mail.Message{
		Subject: "Welcome",
		HTML:    `<html><head><style>h1 { color: #111; font-size: 24px }</style></head><body><h1>Welcome</h1></body></html>`,
	})

	email := box.only(t)
	style := styleOf(t, email.HTML, "h1")
	if style["color"] != "#111" || style["font-size"] != "24px" {
		t.Errorf("h1 style = %v, want color #111 and font-size 24px", style)
	}
	if styles := styleElements(t, email.HTML); len(styles) != 0 {
		t.Errorf("<style> elements = %q, want none once every rule is inlined", styles)
	}
	if !email.HasTo("taylor@example.com") || email.Subject != "Welcome" {
		t.Errorf("email = %+v, want the recipient and subject that were sent", email)
	}
}

func TestEmailSentThroughAnotherMailerByNameIsNotInlined(t *testing.T) {
	t.Parallel()
	box := new(outbox)
	client := newApp(t, box)
	body := `<style>p { color: red }</style><p>Hi</p>`

	err := mail.Use("outbox").To(mail.Addr("taylor@example.com")).Send(client.Context(), mail.Message{Subject: "By name", HTML: body})
	if err != nil {
		t.Fatal(err)
	}

	if got := box.only(t).HTML; got != body {
		t.Errorf("HTML = %q, want %q", got, body)
	}
}

func TestQueuedEmailIsInlinedWhenTheWorkerSendsIt(t *testing.T) {
	t.Parallel()
	box := new(outbox)
	client := newApp(t, box)

	err := mail.To(mail.Addr("taylor@example.com")).Queue(client.Context(), mail.Message{
		Subject: "Queued",
		HTML:    `<style>p { color: red }</style><p>Queued</p>`,
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := styleOf(t, box.only(t).HTML, "p")["color"]; got != "red" {
		t.Errorf("p color = %q, want red", got)
	}
}

type member struct {
	email string
}

func (m member) MailAddress() mail.Address {
	return mail.Addr(m.email)
}

type welcome struct{}

func (welcome) Messages(member) (notification.Messages, error) {
	return notification.Messages{Mail: mail.Message{Subject: "Welcome", HTML: `<style>p { color: red }</style><p>Welcome</p>`}}, nil
}

func TestNotificationEmailIsInlined(t *testing.T) {
	t.Parallel()
	box := new(outbox)
	client := newApp(t, box)

	if err := notification.Send(client.Context(), welcome{}, member{email: "taylor@example.com"}); err != nil {
		t.Fatal(err)
	}

	if got := styleOf(t, box.only(t).HTML, "p")["color"]; got != "red" {
		t.Errorf("p color = %q, want red", got)
	}
}

func TestTheTextBodyIsLeftAlone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		message mail.Message
	}{
		{"generated from the HTML", mail.Message{HTML: `<style>p { color: red }</style><p>Hello <strong>there</strong></p>`}},
		{"written by hand", mail.Message{HTML: `<style>p { color: red }</style><p>Hello</p>`, Text: "Hello, p { color: red } stays as written."}},
		{"without an HTML body", mail.Message{Text: "Only text."}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			box := new(outbox)
			client := newApp(t, box)
			test.message.Subject = "Text"
			rendered, err := mail.To(mail.Addr("taylor@example.com")).Render(client.Context(), test.message)
			if err != nil {
				t.Fatal(err)
			}

			send(t, client, test.message)

			email := box.only(t)
			if email.Text != rendered.Text {
				t.Errorf("text = %q, want %q", email.Text, rendered.Text)
			}
			if test.message.HTML == "" && email.HTML != "" {
				t.Errorf("HTML = %q, want none for a text-only email", email.HTML)
			}
		})
	}
}

func TestEmailWithoutCSSIsPassedOnAsRendered(t *testing.T) {
	t.Parallel()
	box := new(outbox)
	client := newApp(t, box)
	body := `<p>Hi&nbsp;there, <a href="https://acme.test">come back</a>.</p>`

	send(t, client, mail.Message{Subject: "Plain", HTML: body})

	if got := box.only(t).HTML; got != body {
		t.Errorf("HTML = %q, want %q", got, body)
	}
}

func TestTurningInliningOffPassesTheEmailOnAsRendered(t *testing.T) {
	t.Parallel()
	box := new(outbox)
	client := newApp(t, box, laraveltest.Env(map[string]string{
		"CSSINLINER_ENABLED": "false",
		"CSSINLINER_FILES":   "resources/css/missing.css",
	}))
	body := `<style>p { color: red }</style><p>Hi</p>`

	send(t, client, mail.Message{Subject: "Off", HTML: body})

	if got := box.only(t).HTML; got != body {
		t.Errorf("HTML = %q, want %q", got, body)
	}
}

func TestTheMailerNeedsAnotherMailerToDeliverTheEmail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		env      map[string]string
		failover []string
		want     string
	}{
		{"unset", map[string]string{}, nil, "set CSSINLINER_MAILER"},
		{"itself", map[string]string{"CSSINLINER_MAILER": "cssinliner"}, nil, "would send each email back to itself"},
		{"a failover that tries it", map[string]string{"CSSINLINER_MAILER": "failover"}, []string{"cssinliner", "log"}, "remove cssinliner from the failover mailers"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			options := laravel.Options{
				Config:   laraveltest.Config(),
				Env:      config.NewEnv(test.env),
				Packages: []laravel.Package{cssinliner.New()},
			}
			options.Config.Mail.Mailer = "cssinliner"
			options.Config.Mail.Failover = test.failover

			app, err := laravel.New(options)
			if err == nil {
				_ = app.Close()
			}

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v, want an error that says %q", err, test.want)
			}
		})
	}
}

type boomerang struct{}

func (boomerang) Send(ctx context.Context, email *mail.Email) error {
	return mail.Use("cssinliner").SendEmail(ctx, email)
}

func TestAMailerThatSendsTheEmailBackFailsInsteadOfLooping(t *testing.T) {
	t.Parallel()
	client := newApp(t, laraveltest.Env(map[string]string{"CSSINLINER_MAILER": "boomerang"}), laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Mailers = map[string]mail.Transport{"boomerang": boomerang{}}
	}))

	err := mail.To(mail.Addr("taylor@example.com")).Send(client.Context(), mail.Message{Subject: "Loop", HTML: `<p>Hi</p>`})

	if err == nil || !strings.Contains(err.Error(), "the boomerang mailer sent the email back to the cssinliner mailer") {
		t.Errorf("got %v, want an error about the loop", err)
	}
}

func TestSendingThroughTheMailerByNameNeedsAnotherMailer(t *testing.T) {
	t.Parallel()
	client := newApp(t, laraveltest.Env(map[string]string{
		"MAIL_MAILER":       "log",
		"CSSINLINER_MAILER": "",
	}))

	err := mail.Use("cssinliner").To(mail.Addr("taylor@example.com")).Send(client.Context(), mail.Message{
		Subject: "By name",
		HTML:    `<p>Hi</p>`,
	})

	if err == nil || !strings.Contains(err.Error(), "set CSSINLINER_MAILER") {
		t.Errorf("got %v, want an error that says to set CSSINLINER_MAILER", err)
	}
}
