package models

type Agent struct {
	ID             int64    `json:"id"`
	Slug           string   `json:"slug"`
	Name           string   `json:"name"`
	Role           string   `json:"role"`
	Jobdescs       []string `json:"jobdescs"`
	JobdescsRaw    string   `json:"-"`
	HomeRoom       string   `json:"home_room"`
	CurrentRoom    string   `json:"current_room"`
	Status         string   `json:"status"`
	CurrentTask    string   `json:"current_task"`
	Progress       int64    `json:"progress"`
	ThoughtBubble  string   `json:"thought_bubble"`
	IsManager      bool     `json:"is_manager"`
	AvatarColor    string   `json:"avatar_color"`
	TotalEarnedUSD float64  `json:"total_earned_usd"`
	PotentialUSD   float64  `json:"potential_usd"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
}

type ActivityLog struct {
	ID        int64   `json:"id"`
	AgentSlug string  `json:"agent_slug"`
	EventType string  `json:"event_type"`
	FromRoom  *string `json:"from_room"`
	ToRoom    *string `json:"to_room"`
	Status    string  `json:"status"`
	Progress  int64   `json:"progress"`
	Message   string  `json:"message"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

type ChatMessage struct {
	ID          int64   `json:"id"`
	AgentSlug   string  `json:"agent_slug"`
	Sender      string  `json:"sender"`
	SenderName  string  `json:"sender_name"`
	Message     string  `json:"message"`
	ReplyStatus string  `json:"reply_status"`
	InReplyTo   *int64  `json:"in_reply_to"`
	FromAgent   *string `json:"from_agent"`
	HopCount    int64   `json:"hop_count"`
	NoReply     bool    `json:"no_reply"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

type TeammateSummary struct {
	Slug           string   `json:"slug"`
	Name           string   `json:"name"`
	Role           string   `json:"role"`
	Jobdescs       []string `json:"jobdescs"`
	IsManager      bool     `json:"is_manager"`
	CurrentRoom    string   `json:"current_room"`
	RoomLabel      string   `json:"room_label"`
	HomeRoom       string   `json:"home_room"`
	Status         string   `json:"status"`
	StatusLabel    string   `json:"status_label"`
	CurrentTask    string   `json:"current_task"`
	Progress       int64    `json:"progress"`
	ThoughtBubble  string   `json:"thought_bubble"`
	TotalEarnedUSD float64  `json:"total_earned_usd"`
	PotentialUSD   float64  `json:"potential_usd"`
	Online         bool     `json:"online"`
}

type RevenueEvent struct {
	ID        int64   `json:"id"`
	AgentSlug string  `json:"agent_slug"`
	Title     string  `json:"title"`
	AmountUSD float64 `json:"amount_usd"`
	Status    string  `json:"status"` // "potential" | "earned"
	Notes     string  `json:"notes"`
	CreatedAt string  `json:"created_at"`
}

type ResearchNote struct {
	ID        int64  `json:"id"`
	AgentSlug string `json:"agent_slug"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Tags      string `json:"tags"`
	SourceURL string `json:"source_url"`
	CreatedAt string `json:"created_at"`
}

type SystemLog struct {
	ID        int64  `json:"id"`
	Source    string `json:"source"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	CreatedAt string `json:"created_at"`
}

type Decision struct {
	ID           int64    `json:"id"`
	AgentSlug    string   `json:"agent_slug"`
	Title        string   `json:"title"`
	Summary      string   `json:"summary"`
	Options      []string `json:"options"`
	OptionsRaw   string   `json:"-"`
	ChosenOption string   `json:"chosen_option"`
	Note         string   `json:"note"`
	Status       string   `json:"status"` // "pending" | "resolved"
	CreatedAt    string   `json:"created_at"`
	ResolvedAt   *string  `json:"resolved_at"`
}
