package model

import "time"

// Plan is a reusable customer plan template (days and traffic quota).
type Plan struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Days        int       `json:"days"`
	TrafficGB   float64   `json:"traffic_gb"` // 0 means unlimited
	PriceToman  int64     `json:"price_toman,omitempty"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CustomerEvent is one entry in a customer's lifecycle history.
type CustomerEvent struct {
	Time   time.Time `json:"time"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail,omitempty"`
}

// Customer owns one or more tunnels. When the plan expires, the traffic quota
// is reached, or the customer is blocked, the linked tunnels are stopped
// automatically and restarted once the customer becomes entitled again.
type Customer struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Contact           string          `json:"contact,omitempty"`
	Notes             string          `json:"notes,omitempty"`
	PlanID            string          `json:"plan_id,omitempty"`
	Days              int             `json:"days,omitempty"`      // renewal period when no plan is set
	TrafficLimitBytes int64           `json:"traffic_limit_bytes"` // 0 means unlimited
	TrafficUsedBytes  int64           `json:"traffic_used_bytes"`
	ExpiresAt         time.Time       `json:"expires_at"`
	Blocked           bool            `json:"blocked"`
	Suspended         bool            `json:"suspended"`
	SuspendReason     string          `json:"suspend_reason,omitempty"`
	Reminder90        bool            `json:"reminder_90,omitempty"`
	Reminder3d        bool            `json:"reminder_3d,omitempty"`
	Reminder1d        bool            `json:"reminder_1d,omitempty"`
	History           []CustomerEvent `json:"history,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}
