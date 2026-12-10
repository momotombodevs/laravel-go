package cssinliner

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/mail"
)

type mailer struct {
	inliner *Inliner
}

type sendingKey struct{}

func (m mailer) Send(ctx context.Context, email *mail.Email) error {
	if m.inliner.mailer == "" {
		return errors.New("cssinliner: set CSSINLINER_MAILER to the mailer that delivers the email, such as resend")
	}
	if ctx.Value(sendingKey{}) != nil {
		return fmt.Errorf("cssinliner: the %s mailer sent the email back to the cssinliner mailer, which would loop forever: set CSSINLINER_MAILER to a mailer that delivers it", m.inliner.mailer)
	}
	ctx = context.WithValue(ctx, sendingKey{}, true)
	inlined := *email
	var err error
	if inlined.HTML, err = m.inliner.inline(email.HTML); err != nil {
		return fmt.Errorf("cssinliner: %w", err)
	}

	return mail.Use(m.inliner.mailer).SendEmail(ctx, &inlined)
}
