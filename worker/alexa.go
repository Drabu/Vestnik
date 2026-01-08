package worker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

type AlexaNotifier struct {
	httpClient *http.Client
}

func NewAlexaNotifier() *AlexaNotifier {
	return &AlexaNotifier{
		httpClient: &http.Client{},
	}
}

func (a *AlexaNotifier) SendNotification(accessCode, message string) error {
	if accessCode == "" {
		return fmt.Errorf("alexa access code not configured for user")
	}

	payload := map[string]string{
		"notification": message,
		"accessCode":   accessCode,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	resp, err := a.httpClient.Post(
		"https://api.notifymyecho.com/v1/NotifyMe",
		"application/json",
		bytes.NewBuffer(body),
	)
	if err != nil {
		return fmt.Errorf("failed to send notification: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("alexa notification failed with status: %d", resp.StatusCode)
	}

	return nil
}
