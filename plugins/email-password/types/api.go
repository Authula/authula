package types

import (
	"errors"
	"strings"

	"github.com/Authula/authula/models"
)

type SignUpRequest struct {
	Name        string         `json:"name" required:"true" nullable:"false"`
	Email       string         `json:"email" required:"true" nullable:"false"`
	Password    string         `json:"password" required:"true" nullable:"false"`
	Image       *string        `json:"image,omitempty" nullable:"true"`
	Metadata    map[string]any `json:"metadata,omitempty" nullable:"true"`
	CallbackURL *string        `json:"callback_url,omitempty" nullable:"true"`
}

func (p *SignUpRequest) Validate() error {
	p.Name = strings.TrimSpace(p.Name)
	p.Email = strings.ToLower(strings.TrimSpace(p.Email))
	if strings.TrimSpace(p.Password) == "" {
		return errors.New("password is required")
	}
	if p.Image != nil {
		*p.Image = strings.TrimSpace(*p.Image)
	}
	if p.CallbackURL != nil {
		*p.CallbackURL = strings.TrimSpace(*p.CallbackURL)
	}
	return nil
}

type SignUpResult struct {
	User         *models.User
	Session      *models.Session
	SessionToken string // Empty string if auto sign-in is disabled
}

type SignUpResponse struct {
	User    *models.User    `json:"user" required:"true" nullable:"false"`
	Session *models.Session `json:"session" required:"true" nullable:"false"`
}

type SignInRequest struct {
	Email       string  `json:"email" required:"true" nullable:"false"`
	Password    string  `json:"password" required:"true" nullable:"false"`
	CallbackURL *string `json:"callback_url,omitempty" nullable:"true"`
}

func (p *SignInRequest) Validate() error {
	p.Email = strings.ToLower(strings.TrimSpace(p.Email))
	if strings.TrimSpace(p.Password) == "" {
		return errors.New("password is required")
	}
	if p.CallbackURL != nil {
		*p.CallbackURL = strings.TrimSpace(*p.CallbackURL)
	}
	return nil
}

type SignInResult struct {
	User         *models.User
	Session      *models.Session
	SessionToken string
}

type SignInResponse struct {
	User    *models.User    `json:"user" required:"true" nullable:"false"`
	Session *models.Session `json:"session" required:"true" nullable:"false"`
}

type VerifyEmailRequest struct {
	Token       string  `json:"token" required:"true" nullable:"false"`
	CallbackURL *string `json:"callback_url,omitempty" nullable:"true"`
}

func (p *VerifyEmailRequest) Validate() error {
	p.Token = strings.TrimSpace(p.Token)
	if p.CallbackURL != nil {
		*p.CallbackURL = strings.TrimSpace(*p.CallbackURL)
	}
	return nil
}

type SendEmailVerificationRequest struct {
	CallbackURL *string `json:"callback_url,omitempty" nullable:"true"`
}

func (p *SendEmailVerificationRequest) Validate() error {
	if p.CallbackURL != nil {
		*p.CallbackURL = strings.TrimSpace(*p.CallbackURL)
	}
	return nil
}

type RequestPasswordResetRequest struct {
	Email       string  `json:"email" required:"true" nullable:"false"`
	CallbackURL *string `json:"callback_url,omitempty" nullable:"true"`
}

func (p *RequestPasswordResetRequest) Validate() error {
	p.Email = strings.ToLower(strings.TrimSpace(p.Email))
	if p.CallbackURL != nil {
		*p.CallbackURL = strings.TrimSpace(*p.CallbackURL)
	}
	return nil
}

type RequestEmailChangeRequest struct {
	NewEmail    string  `json:"new_email" required:"true" nullable:"false"`
	CallbackURL *string `json:"callback_url,omitempty" nullable:"true"`
}

func (p *RequestEmailChangeRequest) Validate() error {
	p.NewEmail = strings.ToLower(strings.TrimSpace(p.NewEmail))
	if p.CallbackURL != nil {
		*p.CallbackURL = strings.TrimSpace(*p.CallbackURL)
	}
	return nil
}

type ChangePasswordRequest struct {
	Token           string `json:"token,omitempty" nullable:"false"`
	Password        string `json:"password" required:"true" nullable:"false"`
	CurrentPassword string `json:"current_password,omitempty" nullable:"true"`
}

func (p *ChangePasswordRequest) Validate() error {
	// Passwords are never trimmed, as leading and trailing whitespace is part
	// of the password. The reset token keeps the historical trimming.
	hasToken := p.Token != ""
	hasCurrentPassword := p.CurrentPassword != ""

	if hasToken && hasCurrentPassword {
		return errors.New("provide only one of token or current_password")
	}
	if !hasToken && !hasCurrentPassword {
		return errors.New("token or current_password is required")
	}

	p.Token = strings.TrimSpace(p.Token)
	if hasToken && p.Token == "" {
		return errors.New("token is required")
	}
	if hasCurrentPassword && strings.TrimSpace(p.CurrentPassword) == "" {
		return errors.New("current_password is required")
	}
	if strings.TrimSpace(p.Password) == "" {
		return errors.New("password is required")
	}
	return nil
}

type ChangePasswordResponse struct {
	Message string `json:"message" required:"true" nullable:"false"`
}

type ChangeEmailResponse struct {
	Message string `json:"message" required:"true" nullable:"false"`
}
