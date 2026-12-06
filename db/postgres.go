package db

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Client struct {
	Pool *pgxpool.Pool
}

func NewClientFromEnv(ctx context.Context) (*Client, error) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return nil, fmt.Errorf("DATABASE_URL environment variable not set")
	}
	return NewClient(ctx, url)
}

func NewClient(ctx context.Context, url string) (*Client, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("failed to create postgres pool: %w", err)
	}
	return &Client{Pool: pool}, nil
}

func (c *Client) VerifyConnection(ctx context.Context) error {
	return c.Pool.Ping(ctx)
}

func (c *Client) Close() {
	c.Pool.Close()
}

// GetUserAlexaCode returns "" when the user has no profile or no code.
func (c *Client) GetUserAlexaCode(ctx context.Context, userID string) (string, error) {
	var code *string
	err := c.Pool.QueryRow(ctx,
		`SELECT alexa_access_code FROM profiles WHERE user_id = $1`, userID).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if code == nil {
		return "", nil
	}
	return *code, nil
}

type AlexaReminderSettings struct {
	AccessToken  string
	RefreshToken string
	ApiEndpoint  string
}

func (c *Client) GetUserAlexaReminderSettings(ctx context.Context, userID string) (*AlexaReminderSettings, error) {
	s := &AlexaReminderSettings{}
	err := c.Pool.QueryRow(ctx, `
		SELECT COALESCE(alexa_reminder_access_token, ''),
		       COALESCE(alexa_reminder_refresh_token, ''),
		       COALESCE(alexa_reminder_api_endpoint, '')
		FROM profiles WHERE user_id = $1`, userID).
		Scan(&s.AccessToken, &s.RefreshToken, &s.ApiEndpoint)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (c *Client) GetUserTimezone(ctx context.Context, userID string) (string, error) {
	var tz *string
	err := c.Pool.QueryRow(ctx, `SELECT timezone FROM profiles WHERE user_id = $1`, userID).Scan(&tz)
	if errors.Is(err, pgx.ErrNoRows) {
		return "UTC", nil
	}
	if err != nil {
		return "UTC", err
	}
	if tz == nil || *tz == "" {
		return "UTC", nil
	}
	return *tz, nil
}
