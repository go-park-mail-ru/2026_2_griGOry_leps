package mail

import "context"

type Disabled struct{}

func (Disabled) SendPasswordReset(context.Context, string, string) error { return nil }

func (Disabled) SendEmailVerification(context.Context, string, string) error { return nil }
