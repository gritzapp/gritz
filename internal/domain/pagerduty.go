package domain

import "time"

// PagerDutyWebhook is a PagerDuty subscription's signing secret stored for an
// org. The secret itself is never read back out of the store with it.
type PagerDutyWebhook struct {
	ID        int64
	OrgID     int64
	Label     string
	CreatedAt time.Time
}
