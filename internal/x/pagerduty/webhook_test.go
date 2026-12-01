package pagerduty

import (
	"os"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp/cmpopts"
	"gotest.tools/v3/assert"
)

func TestSignWebhook(t *testing.T) {
	// Act
	sig := SignWebhook([]byte(`{"event":{}}`), "s3cret")

	// Assert - computed independently with openssl dgst -sha256 -hmac
	assert.Equal(t, sig, "v1=352991ebcbce339cc66a2794cf09fe782c95f38e7988e48bda8ded984a11311c")
}

func TestVerifyWebhook(t *testing.T) {
	body := []byte(`{"event":{}}`)
	valid := "v1=352991ebcbce339cc66a2794cf09fe782c95f38e7988e48bda8ded984a11311c"
	other := SignWebhook(body, "other")

	tests := []struct {
		name    string
		header  string
		secrets []string
		err     string
	}{
		{"single signature", valid, []string{"s3cret"}, ""},
		{"rotating, new signature first", valid + "," + other, []string{"s3cret"}, ""},
		{"rotating, new signature last", other + "," + valid, []string{"s3cret"}, ""},
		{"space after comma", other + ", " + valid, []string{"s3cret"}, ""},
		{"second secret matches", valid, []string{"unrelated", "s3cret"}, ""},
		{"other versions ignored", "v2=abc," + valid, []string{"s3cret"}, ""},
		{"malformed entry ignored", "v1=zz," + valid, []string{"s3cret"}, ""},
		{"no secret matches", valid + "," + other, []string{"unrelated"}, "signature mismatch"},
		{"tampered signature", "v1=352991ebcbce339cc66a2794cf09fe782c95f38e7988e48bda8ded984a11311d", []string{"s3cret"}, "signature mismatch"},
		{"missing header", "", []string{"s3cret"}, "missing X-PagerDuty-Signature header"},
		{"no v1 signature", "v2=abc", []string{"s3cret"}, "no v1 signature"},
		{"bare hex", "352991ebcbce339cc66a2794cf09fe782c95f38e7988e48bda8ded984a11311c", []string{"s3cret"}, "no v1 signature"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := VerifyWebhook(body, tt.header, tt.secrets)

			if tt.err == "" {
				assert.NilError(t, err)
			} else {
				assert.ErrorContains(t, err, tt.err)
			}
		})
	}
}

func TestVerifyWebhook_BodyTampered(t *testing.T) {
	// Arrange
	sig := SignWebhook([]byte(`{"event":{"id":"a"}}`), "s3cret")

	// Act
	err := VerifyWebhook([]byte(`{"event":{"id":"b"}}`), sig, []string{"s3cret"})

	// Assert
	assert.ErrorContains(t, err, "signature mismatch")
}

func TestParseWebhook_IncidentTriggered(t *testing.T) {
	// Arrange
	body, err := os.ReadFile("testdata/incident_triggered.json")
	assert.NilError(t, err)

	// Act
	w, err := ParseWebhook(body)
	assert.NilError(t, err)
	inc, err := w.Event.Incident()

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		w.Event,
		Event{
			ID:           "01DEN3VNJ6TQMW7E0DQAKSV6GI",
			EventType:    "incident.triggered",
			ResourceType: "incident",
			OccurredAt:   time.Date(2020, 10, 2, 18, 45, 22, 169000000, time.UTC),
			Agent: &Reference{
				ID:      "PLH1HKV",
				Type:    "user_reference",
				Summary: "Tenex Engineer",
				HTMLURL: "https://acme.pagerduty.com/users/PLH1HKV",
			},
		},
		cmpopts.IgnoreFields(Event{}, "Data"),
	)
	assert.DeepEqual(t,
		inc,
		&Incident{
			ID:          "PGR0VU2",
			Number:      2,
			Title:       "A little bump in the road",
			Status:      "triggered",
			Urgency:     "high",
			IncidentKey: "d3640fbd41094207a1c11e58e46b1662",
			HTMLURL:     "https://acme.pagerduty.com/incidents/PGR0VU2",
			Service: Reference{
				ID:      "PF9KMXH",
				Type:    "service_reference",
				Summary: "API Service",
				HTMLURL: "https://acme.pagerduty.com/services/PF9KMXH",
			},
			EscalationPolicy: Reference{
				ID:      "PUS0KTE",
				Type:    "escalation_policy_reference",
				Summary: "Default",
				HTMLURL: "https://acme.pagerduty.com/escalation_policies/PUS0KTE",
			},
			Teams: []Reference{{
				ID:      "PFCVPS0",
				Type:    "team_reference",
				Summary: "Engineering",
				HTMLURL: "https://acme.pagerduty.com/teams/PFCVPS0",
			}},
			Assignees: []Reference{{
				ID:      "PTUXL6G",
				Type:    "user_reference",
				Summary: "User 123",
				HTMLURL: "https://acme.pagerduty.com/users/PTUXL6G",
			}},
			Priority: &Reference{
				ID:      "PSO75BM",
				Type:    "priority_reference",
				Summary: "P1",
				HTMLURL: "https://acme.pagerduty.com/account/incident_priorities",
			},
		},
	)
}

func TestParseWebhook_NoAgentNoPriority(t *testing.T) {
	// Arrange
	body, err := os.ReadFile("testdata/incident_resolved.json")
	assert.NilError(t, err)

	// Act
	w, err := ParseWebhook(body)
	assert.NilError(t, err)
	inc, err := w.Event.Incident()

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		w.Event,
		Event{
			ID:           "01DEN3VNK0QJ9V5J5O0P2TZGHX",
			EventType:    "incident.resolved",
			ResourceType: "incident",
			OccurredAt:   time.Date(2020, 10, 2, 19, 1, 7, 552000000, time.UTC),
		},
		cmpopts.IgnoreFields(Event{}, "Data"),
	)
	assert.DeepEqual(t,
		inc,
		&Incident{
			ID:          "PGR0VU2",
			Number:      2,
			Title:       "A little bump in the road",
			Status:      "resolved",
			Urgency:     "low",
			IncidentKey: "d3640fbd41094207a1c11e58e46b1662",
			HTMLURL:     "https://acme.eu.pagerduty.com/incidents/PGR0VU2",
			Service: Reference{
				ID:      "PF9KMXH",
				Type:    "service_reference",
				Summary: "API Service",
				HTMLURL: "https://acme.eu.pagerduty.com/services/PF9KMXH",
			},
			EscalationPolicy: Reference{
				ID:      "PUS0KTE",
				Type:    "escalation_policy_reference",
				Summary: "Default",
				HTMLURL: "https://acme.eu.pagerduty.com/escalation_policies/PUS0KTE",
			},
			Teams:     []Reference{},
			Assignees: []Reference{},
		},
	)
}

func TestParseWebhook_IncidentAnnotated(t *testing.T) {
	// Arrange
	body, err := os.ReadFile("testdata/incident_annotated.json")
	assert.NilError(t, err)

	// Act
	w, err := ParseWebhook(body)
	assert.NilError(t, err)
	note, err := w.Event.Note()

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		w.Event,
		Event{
			ID:           "01DEN3VNKP2B6N4Q3S5D7Z8XYA",
			EventType:    "incident.annotated",
			ResourceType: "incident",
			OccurredAt:   time.Date(2020, 10, 2, 18, 50, 12, 11000000, time.UTC),
			Agent: &Reference{
				ID:      "PLH1HKV",
				Type:    "user_reference",
				Summary: "Tenex Engineer",
				HTMLURL: "https://acme.pagerduty.com/users/PLH1HKV",
			},
		},
		cmpopts.IgnoreFields(Event{}, "Data"),
	)
	assert.DeepEqual(t,
		note,
		&IncidentNote{
			ID:      "PWL7QXS",
			Content: "Rolled back the 18:30 deploy.",
			Incident: Reference{
				ID:      "PGR0VU2",
				Type:    "incident_reference",
				Summary: "A little bump in the road",
				HTMLURL: "https://acme.pagerduty.com/incidents/PGR0VU2",
			},
		},
	)
}

func TestParseWebhook_InvalidJSON(t *testing.T) {
	// Act
	_, err := ParseWebhook([]byte(`{"event":`))

	// Assert
	assert.ErrorContains(t, err, "unexpected end of JSON input")
}
