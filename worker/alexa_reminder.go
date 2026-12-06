package worker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type AlexaReminderService struct {
	httpClient *http.Client
}

type AlexaReminderRequest struct {
	RequestTime      string                `json:"requestTime"`
	Trigger          AlexaReminderTrigger  `json:"trigger"`
	AlertInfo        AlexaAlertInfo        `json:"alertInfo"`
	PushNotification AlexaPushNotification `json:"pushNotification"`
}

type AlexaReminderTrigger struct {
	Type          string `json:"type"`
	ScheduledTime string `json:"scheduledTime"`
	TimeZoneId    string `json:"timeZoneId"`
}

type AlexaAlertInfo struct {
	SpokenInfo AlexaSpokenInfo `json:"spokenInfo"`
}

type AlexaSpokenInfo struct {
	Content []AlexaSpokenContent `json:"content"`
}

type AlexaSpokenContent struct {
	Locale string `json:"locale"`
	Text   string `json:"text"`
}

type AlexaPushNotification struct {
	Status string `json:"status"`
}

type AlexaReminderResponse struct {
	AlertToken  string `json:"alertToken"`
	CreatedTime string `json:"createdTime"`
	Status      string `json:"status"`
}

func NewAlexaReminderService() *AlexaReminderService {
	return &AlexaReminderService{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// CreateReminder creates a reminder on the user's Alexa device
// apiEndpoint: e.g., "https://api.amazonalexa.com"
// accessToken: LWA access token with alexa::alerts:reminders:skill:readwrite scope
// scheduledTime: ISO 8601 format, e.g., "2024-01-15T14:30:00"
// timezone: IANA timezone, e.g., "Asia/Kolkata"
// message: The reminder text
func (s *AlexaReminderService) CreateReminder(apiEndpoint, accessToken, scheduledTime, timezone, message string) (*AlexaReminderResponse, error) {
	if accessToken == "" {
		return nil, fmt.Errorf("alexa reminder access token not configured")
	}

	reqBody := AlexaReminderRequest{
		RequestTime: time.Now().UTC().Format("2006-01-02T15:04:05.000"),
		Trigger: AlexaReminderTrigger{
			Type:          "SCHEDULED_ABSOLUTE",
			ScheduledTime: scheduledTime,
			TimeZoneId:    timezone,
		},
		AlertInfo: AlexaAlertInfo{
			SpokenInfo: AlexaSpokenInfo{
				Content: []AlexaSpokenContent{
					{
						Locale: "en-US",
						Text:   message,
					},
				},
			},
		},
		PushNotification: AlexaPushNotification{
			Status: "ENABLED",
		},
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/v1/alerts/reminders", apiEndpoint)
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", accessToken))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 401 {
		return nil, fmt.Errorf("unauthorized: access token may be expired")
	}

	if resp.StatusCode != 201 {
		return nil, fmt.Errorf("alexa reminder creation failed with status: %d", resp.StatusCode)
	}

	var reminderResp AlexaReminderResponse
	if err := json.NewDecoder(resp.Body).Decode(&reminderResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &reminderResp, nil
}
