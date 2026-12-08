package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/zieru/muse-virtual-office/internal/models"
	"github.com/zieru/muse-virtual-office/internal/persona"
)

type Store struct {
	SQL *sql.DB
}

func Open(sqlitePath string) (*Store, error) {
	if sqlitePath != ":memory:" {
		dir := filepath.Dir(sqlitePath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db dir: %w", err)
			}
		}
	}

	dsn := sqlitePath
	if sqlitePath != ":memory:" {
		dsn = fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)", sqlitePath)
	}

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if sqlitePath == ":memory:" {
		sqlDB.SetMaxOpenConns(1)
	} else {
		sqlDB.SetMaxOpenConns(4)
	}

	return &Store{SQL: sqlDB}, nil
}

func (s *Store) Migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS agents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			slug TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			role TEXT NOT NULL,
			home_room TEXT NOT NULL,
			current_room TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'idle',
			current_task TEXT NOT NULL DEFAULT '',
			progress INTEGER NOT NULL DEFAULT 0,
			thought_bubble TEXT NOT NULL DEFAULT '',
			is_manager BOOLEAN NOT NULL DEFAULT 0,
			avatar_color TEXT NOT NULL DEFAULT '#38bdf8',
			jobdescs TEXT NOT NULL DEFAULT '[]',
			total_earned_usd REAL NOT NULL DEFAULT 0,
			potential_usd REAL NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS activity_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			agent_slug TEXT NOT NULL,
			event_type TEXT NOT NULL,
			from_room TEXT NULL,
			to_room TEXT NULL,
			status TEXT NOT NULL,
			progress INTEGER NOT NULL DEFAULT 0,
			message TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_activity_logs_agent_created ON activity_logs(agent_slug, created_at);`,
		`CREATE TABLE IF NOT EXISTS chat_messages (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			agent_slug TEXT NOT NULL,
			sender TEXT NOT NULL,
			sender_name TEXT NOT NULL,
			message TEXT NOT NULL,
			reply_status TEXT NOT NULL DEFAULT 'answered',
			in_reply_to INTEGER NULL,
			from_agent TEXT NULL,
			hop_count INTEGER NOT NULL DEFAULT 0,
			no_reply BOOLEAN NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_chat_messages_agent_created ON chat_messages(agent_slug, created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_chat_messages_reply_created ON chat_messages(reply_status, created_at);`,
		`CREATE TABLE IF NOT EXISTS revenue_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			agent_slug TEXT NOT NULL,
			title TEXT NOT NULL,
			amount_usd REAL NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'earned',
			notes TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_revenue_events_agent_created ON revenue_events(agent_slug, created_at);`,
		`CREATE TABLE IF NOT EXISTS research_notes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			agent_slug TEXT NOT NULL,
			title TEXT NOT NULL,
			summary TEXT NOT NULL,
			tags TEXT NOT NULL DEFAULT '',
			source_url TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_research_notes_agent_created ON research_notes(agent_slug, created_at);`,
		`CREATE TABLE IF NOT EXISTS system_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT NOT NULL DEFAULT 'system',
			level TEXT NOT NULL DEFAULT 'info',
			message TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_system_logs_created ON system_logs(created_at);`,
		`CREATE TABLE IF NOT EXISTS decisions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			agent_slug TEXT NOT NULL,
			title TEXT NOT NULL,
			summary TEXT NOT NULL DEFAULT '',
			options TEXT NOT NULL DEFAULT '[]',
			chosen_option TEXT NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			created_at TEXT NOT NULL,
			resolved_at TEXT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_decisions_status_created ON decisions(status, created_at);`,
	}

	for _, q := range stmts {
		if _, err := s.SQL.Exec(q); err != nil {
			return fmt.Errorf("migrate exec: %w", err)
		}
	}

	if err := s.ensureColumn("agents", "is_manager", "BOOLEAN NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("agents", "avatar_color", "TEXT NOT NULL DEFAULT '#38bdf8'"); err != nil {
		return err
	}
	if err := s.ensureColumn("agents", "jobdescs", "TEXT NOT NULL DEFAULT '[]'"); err != nil {
		return err
	}
	if err := s.ensureColumn("agents", "total_earned_usd", "REAL NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("agents", "potential_usd", "REAL NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("chat_messages", "from_agent", "TEXT NULL"); err != nil {
		return err
	}
	if err := s.ensureColumn("chat_messages", "hop_count", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn("chat_messages", "no_reply", "BOOLEAN NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	return nil
}

func (s *Store) ensureColumn(table, col, def string) error {
	rows, err := s.SQL.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if strings.EqualFold(name, col) {
			return nil
		}
	}

	_, err = s.SQL.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, col, def))
	return err
}

func NowUTC() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000000Z")
}

func (s *Store) ListAgents() ([]models.Agent, error) {
	rows, err := s.SQL.Query(`
		SELECT id, slug, name, role, home_room, current_room, status, current_task, progress,
		       thought_bubble, is_manager, avatar_color, jobdescs, total_earned_usd, potential_usd,
		       created_at, updated_at
		FROM agents
		ORDER BY is_manager DESC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.Agent, 0)
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) FindAgentBySlug(slug string) (*models.Agent, error) {
	row := s.SQL.QueryRow(`
		SELECT id, slug, name, role, home_room, current_room, status, current_task, progress,
		       thought_bubble, is_manager, avatar_color, jobdescs, total_earned_usd, potential_usd,
		       created_at, updated_at
		FROM agents WHERE slug = ? LIMIT 1
	`, slug)
	var a models.Agent
	err := row.Scan(
		&a.ID, &a.Slug, &a.Name, &a.Role, &a.HomeRoom, &a.CurrentRoom,
		&a.Status, &a.CurrentTask, &a.Progress, &a.ThoughtBubble,
		&a.IsManager, &a.AvatarColor, &a.JobdescsRaw, &a.TotalEarnedUSD, &a.PotentialUSD,
		&a.CreatedAt, &a.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.Jobdescs = persona.EffectiveJobdescs(a)
	return &a, nil
}

func scanAgent(rows *sql.Rows) (models.Agent, error) {
	var a models.Agent
	err := rows.Scan(
		&a.ID, &a.Slug, &a.Name, &a.Role, &a.HomeRoom, &a.CurrentRoom,
		&a.Status, &a.CurrentTask, &a.Progress, &a.ThoughtBubble,
		&a.IsManager, &a.AvatarColor, &a.JobdescsRaw, &a.TotalEarnedUSD, &a.PotentialUSD,
		&a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return a, err
	}
	a.Jobdescs = persona.EffectiveJobdescs(a)
	return a, nil
}

func (s *Store) CreateAgent(a models.Agent) (models.Agent, error) {
	now := NowUTC()
	res, err := s.SQL.Exec(`
		INSERT INTO agents (slug, name, role, home_room, current_room, status, current_task, progress,
		                    thought_bubble, is_manager, avatar_color, jobdescs, total_earned_usd, potential_usd, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, a.Slug, a.Name, a.Role, a.HomeRoom, a.CurrentRoom, a.Status, a.CurrentTask, a.Progress,
		a.ThoughtBubble, a.IsManager, a.AvatarColor, a.JobdescsRaw, a.TotalEarnedUSD, a.PotentialUSD, now, now)
	if err != nil {
		return a, err
	}
	id, _ := res.LastInsertId()
	a.ID = id
	a.CreatedAt = now
	a.UpdatedAt = now
	a.Jobdescs = persona.ParseJobdescs(a.JobdescsRaw)
	a.Jobdescs = persona.EffectiveJobdescs(a)
	return a, nil
}

func (s *Store) UpdateAgent(a models.Agent) (models.Agent, error) {
	now := NowUTC()
	_, err := s.SQL.Exec(`
		UPDATE agents
		SET name = ?, role = ?, home_room = ?, current_room = ?, status = ?, current_task = ?,
		    progress = ?, thought_bubble = ?, is_manager = ?, avatar_color = ?, jobdescs = ?,
		    total_earned_usd = ?, potential_usd = ?, updated_at = ?
		WHERE id = ?
	`, a.Name, a.Role, a.HomeRoom, a.CurrentRoom, a.Status, a.CurrentTask,
		a.Progress, a.ThoughtBubble, a.IsManager, a.AvatarColor, a.JobdescsRaw,
		a.TotalEarnedUSD, a.PotentialUSD, now, a.ID)
	if err != nil {
		return a, err
	}
	a.UpdatedAt = now
	a.Jobdescs = persona.ParseJobdescs(a.JobdescsRaw)
	a.Jobdescs = persona.EffectiveJobdescs(a)
	return a, nil
}

func (s *Store) DeleteAgentBySlug(slug string) error {
	_, err := s.SQL.Exec(`DELETE FROM agents WHERE slug = ?`, slug)
	return err
}

func (s *Store) DemoteOtherManagers(exceptSlug string) ([]models.Agent, error) {
	rows, err := s.SQL.Query(`
		SELECT id, slug, name, role, home_room, current_room, status, current_task, progress,
		       thought_bubble, is_manager, avatar_color, jobdescs, total_earned_usd, potential_usd,
		       created_at, updated_at
		FROM agents WHERE is_manager = 1 AND slug != ?
	`, exceptSlug)
	if err != nil {
		return nil, err
	}
	var demoted []models.Agent
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		demoted = append(demoted, a)
	}
	rows.Close()

	if len(demoted) == 0 {
		return nil, nil
	}
	now := NowUTC()
	if _, err := s.SQL.Exec(`UPDATE agents SET is_manager = 0, updated_at = ? WHERE is_manager = 1 AND slug != ?`, now, exceptSlug); err != nil {
		return nil, err
	}
	for i := range demoted {
		demoted[i].IsManager = false
		demoted[i].UpdatedAt = now
	}
	return demoted, nil
}

func (s *Store) RecordRevenueEvent(ev models.RevenueEvent) (models.RevenueEvent, *models.Agent, error) {
	now := NowUTC()
	ev.CreatedAt = now
	res, err := s.SQL.Exec(`
		INSERT INTO revenue_events (agent_slug, title, amount_usd, status, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, ev.AgentSlug, ev.Title, ev.AmountUSD, ev.Status, ev.Notes, now)
	if err != nil {
		return ev, nil, err
	}
	ev.ID, _ = res.LastInsertId()

	ag, err := s.FindAgentBySlug(ev.AgentSlug)
	if err != nil || ag == nil {
		return ev, nil, err
	}

	if ev.Status == "earned" {
		ag.TotalEarnedUSD += ev.AmountUSD
		if ag.PotentialUSD > 0 {
			ag.PotentialUSD -= min(ag.PotentialUSD, ev.AmountUSD)
		}
	} else if ev.Status == "potential" {
		ag.PotentialUSD += ev.AmountUSD
	}

	updated, err := s.UpdateAgent(*ag)
	if err != nil {
		return ev, nil, err
	}
	return ev, &updated, nil
}

func (s *Store) ListRevenueEvents(agentSlug string, limit int) ([]models.RevenueEvent, error) {
	var rows *sql.Rows
	var err error
	if agentSlug != "" {
		rows, err = s.SQL.Query(`
			SELECT id, agent_slug, title, amount_usd, status, notes, created_at
			FROM revenue_events WHERE agent_slug = ? ORDER BY id DESC LIMIT ?
		`, agentSlug, limit)
	} else {
		rows, err = s.SQL.Query(`
			SELECT id, agent_slug, title, amount_usd, status, notes, created_at
			FROM revenue_events ORDER BY id DESC LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.RevenueEvent, 0)
	for rows.Next() {
		var ev models.RevenueEvent
		if err := rows.Scan(&ev.ID, &ev.AgentSlug, &ev.Title, &ev.AmountUSD, &ev.Status, &ev.Notes, &ev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Store) RevenueTotals() (float64, float64, error) {
	var earned, potential sql.NullFloat64
	err := s.SQL.QueryRow(`SELECT COALESCE(SUM(total_earned_usd), 0), COALESCE(SUM(potential_usd), 0) FROM agents`).Scan(&earned, &potential)
	return earned.Float64, potential.Float64, err
}

func (s *Store) CreateResearchNote(n models.ResearchNote) (models.ResearchNote, error) {
	now := NowUTC()
	n.CreatedAt = now
	res, err := s.SQL.Exec(`
		INSERT INTO research_notes (agent_slug, title, summary, tags, source_url, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, n.AgentSlug, n.Title, n.Summary, n.Tags, n.SourceURL, now)
	if err != nil {
		return n, err
	}
	n.ID, _ = res.LastInsertId()
	return n, nil
}

func (s *Store) ListResearchNotes(agentSlug, query string, limit int) ([]models.ResearchNote, error) {
	clauses := []string{"1=1"}
	args := make([]any, 0, 5)
	if agentSlug != "" {
		clauses = append(clauses, "agent_slug = ?")
		args = append(args, agentSlug)
	}
	if q := strings.TrimSpace(query); q != "" {
		like := "%" + q + "%"
		clauses = append(clauses, "(title LIKE ? OR summary LIKE ? OR tags LIKE ?)")
		args = append(args, like, like, like)
	}
	args = append(args, limit)

	sqlStr := fmt.Sprintf(`
		SELECT id, agent_slug, title, summary, tags, source_url, created_at
		FROM research_notes
		WHERE %s
		ORDER BY id DESC LIMIT ?
	`, strings.Join(clauses, " AND "))

	rows, err := s.SQL.Query(sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.ResearchNote, 0)
	for rows.Next() {
		var n models.ResearchNote
		if err := rows.Scan(&n.ID, &n.AgentSlug, &n.Title, &n.Summary, &n.Tags, &n.SourceURL, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) CreateLog(l models.ActivityLog) (models.ActivityLog, error) {
	now := NowUTC()
	res, err := s.SQL.Exec(`
		INSERT INTO activity_logs (agent_slug, event_type, from_room, to_room, status, progress, message, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, l.AgentSlug, l.EventType, l.FromRoom, l.ToRoom, l.Status, l.Progress, l.Message, now, now)
	if err != nil {
		return l, err
	}
	id, _ := res.LastInsertId()
	l.ID = id
	l.CreatedAt = now
	l.UpdatedAt = now
	return l, nil
}

func (s *Store) ListRecentLogs(limit int) ([]models.ActivityLog, error) {
	return s.queryLogs(`
		SELECT id, agent_slug, event_type, from_room, to_room, status, progress, message, created_at, updated_at
		FROM activity_logs ORDER BY id DESC LIMIT ?
	`, limit)
}

func (s *Store) ListAgentLogs(slug string, limit int) ([]models.ActivityLog, error) {
	return s.queryLogs(`
		SELECT id, agent_slug, event_type, from_room, to_room, status, progress, message, created_at, updated_at
		FROM activity_logs WHERE agent_slug = ? ORDER BY id DESC LIMIT ?
	`, slug, limit)
}

func (s *Store) queryLogs(query string, args ...any) ([]models.ActivityLog, error) {
	rows, err := s.SQL.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.ActivityLog, 0)
	for rows.Next() {
		var l models.ActivityLog
		if err := rows.Scan(&l.ID, &l.AgentSlug, &l.EventType, &l.FromRoom, &l.ToRoom, &l.Status, &l.Progress, &l.Message, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) CreateChatMessage(m models.ChatMessage) (models.ChatMessage, error) {
	now := NowUTC()
	res, err := s.SQL.Exec(`
		INSERT INTO chat_messages (agent_slug, sender, sender_name, message, reply_status, in_reply_to, from_agent, hop_count, no_reply, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, m.AgentSlug, m.Sender, m.SenderName, m.Message, m.ReplyStatus, m.InReplyTo, m.FromAgent, m.HopCount, m.NoReply, now, now)
	if err != nil {
		return m, err
	}
	id, _ := res.LastInsertId()
	m.ID = id
	m.CreatedAt = now
	m.UpdatedAt = now
	return m, nil
}

func (s *Store) FindChatMessage(id int64) (*models.ChatMessage, error) {
	row := s.SQL.QueryRow(`
		SELECT id, agent_slug, sender, sender_name, message, reply_status, in_reply_to, from_agent, hop_count, no_reply, created_at, updated_at
		FROM chat_messages WHERE id = ? LIMIT 1
	`, id)
	var m models.ChatMessage
	err := row.Scan(&m.ID, &m.AgentSlug, &m.Sender, &m.SenderName, &m.Message, &m.ReplyStatus, &m.InReplyTo, &m.FromAgent, &m.HopCount, &m.NoReply, &m.CreatedAt, &m.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) ListRecentChats(limit int) ([]models.ChatMessage, error) {
	return s.queryChats(`
		SELECT id, agent_slug, sender, sender_name, message, reply_status, in_reply_to, from_agent, hop_count, no_reply, created_at, updated_at
		FROM chat_messages ORDER BY id DESC LIMIT ?
	`, limit)
}

func (s *Store) ListPendingInbox(agentSlug string, limit int) ([]models.ChatMessage, error) {
	if agentSlug != "" {
		return s.queryChats(`
			SELECT id, agent_slug, sender, sender_name, message, reply_status, in_reply_to, from_agent, hop_count, no_reply, created_at, updated_at
			FROM chat_messages
			WHERE reply_status = 'pending' AND agent_slug = ? AND sender IN ('user', 'peer')
			ORDER BY id ASC LIMIT ?
		`, agentSlug, limit)
	}
	return s.queryChats(`
		SELECT id, agent_slug, sender, sender_name, message, reply_status, in_reply_to, from_agent, hop_count, no_reply, created_at, updated_at
		FROM chat_messages
		WHERE reply_status = 'pending' AND sender IN ('user', 'peer')
		ORDER BY id ASC LIMIT ?
	`, limit)
}

func (s *Store) FindLatestReplyFor(inReplyTo int64) (*models.ChatMessage, error) {
	row := s.SQL.QueryRow(`
		SELECT id, agent_slug, sender, sender_name, message, reply_status, in_reply_to, from_agent, hop_count, no_reply, created_at, updated_at
		FROM chat_messages WHERE in_reply_to = ? ORDER BY id DESC LIMIT 1
	`, inReplyTo)
	var m models.ChatMessage
	err := row.Scan(&m.ID, &m.AgentSlug, &m.Sender, &m.SenderName, &m.Message, &m.ReplyStatus, &m.InReplyTo, &m.FromAgent, &m.HopCount, &m.NoReply, &m.CreatedAt, &m.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) MarkChatAnswered(id int64) error {
	_, err := s.SQL.Exec(`UPDATE chat_messages SET reply_status = 'answered', updated_at = ? WHERE id = ?`, NowUTC(), id)
	return err
}

func (s *Store) queryChats(query string, args ...any) ([]models.ChatMessage, error) {
	rows, err := s.SQL.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.ChatMessage, 0)
	for rows.Next() {
		var m models.ChatMessage
		if err := rows.Scan(&m.ID, &m.AgentSlug, &m.Sender, &m.SenderName, &m.Message, &m.ReplyStatus, &m.InReplyTo, &m.FromAgent, &m.HopCount, &m.NoReply, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) CreateSystemLog(l models.SystemLog) (models.SystemLog, error) {
	now := NowUTC()
	if strings.TrimSpace(l.Source) == "" {
		l.Source = "system"
	}
	if strings.TrimSpace(l.Level) == "" {
		l.Level = "info"
	}
	res, err := s.SQL.Exec(`
		INSERT INTO system_logs (source, level, message, created_at)
		VALUES (?, ?, ?, ?)
	`, l.Source, l.Level, l.Message, now)
	if err != nil {
		return l, err
	}
	id, _ := res.LastInsertId()
	l.ID = id
	l.CreatedAt = now
	return l, nil
}

func (s *Store) ListSystemLogs(limit int) ([]models.SystemLog, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.SQL.Query(`
		SELECT id, source, level, message, created_at
		FROM system_logs ORDER BY id DESC LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.SystemLog, 0)
	for rows.Next() {
		var l models.SystemLog
		if err := rows.Scan(&l.ID, &l.Source, &l.Level, &l.Message, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) CreateDecision(d models.Decision) (models.Decision, error) {
	now := NowUTC()
	if d.Options == nil {
		d.Options = []string{}
	}
	raw, _ := json.Marshal(d.Options)
	d.OptionsRaw = string(raw)
	d.Status = "pending"
	res, err := s.SQL.Exec(`
		INSERT INTO decisions (agent_slug, title, summary, options, chosen_option, note, status, created_at)
		VALUES (?, ?, ?, ?, '', '', 'pending', ?)
	`, d.AgentSlug, d.Title, d.Summary, d.OptionsRaw, now)
	if err != nil {
		return d, err
	}
	id, _ := res.LastInsertId()
	d.ID = id
	d.CreatedAt = now
	return d, nil
}

func (s *Store) ListDecisions(status string, limit int) ([]models.Decision, error) {
	if limit <= 0 {
		limit = 40
	}
	q := `SELECT id, agent_slug, title, summary, options, chosen_option, note, status, created_at, resolved_at FROM decisions`
	var args []any
	if status != "" {
		q += ` WHERE status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.SQL.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.Decision, 0)
	for rows.Next() {
		var d models.Decision
		if err := rows.Scan(&d.ID, &d.AgentSlug, &d.Title, &d.Summary, &d.OptionsRaw, &d.ChosenOption, &d.Note, &d.Status, &d.CreatedAt, &d.ResolvedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(d.OptionsRaw), &d.Options)
		if d.Options == nil {
			d.Options = []string{}
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) FindDecisionByID(id int64) (*models.Decision, error) {
	row := s.SQL.QueryRow(`
		SELECT id, agent_slug, title, summary, options, chosen_option, note, status, created_at, resolved_at
		FROM decisions WHERE id = ? LIMIT 1
	`, id)
	var d models.Decision
	err := row.Scan(&d.ID, &d.AgentSlug, &d.Title, &d.Summary, &d.OptionsRaw, &d.ChosenOption, &d.Note, &d.Status, &d.CreatedAt, &d.ResolvedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(d.OptionsRaw), &d.Options)
	if d.Options == nil {
		d.Options = []string{}
	}
	return &d, nil
}

func (s *Store) ResolveDecision(id int64, chosenOption, note string) (*models.Decision, error) {
	now := NowUTC()
	_, err := s.SQL.Exec(`
		UPDATE decisions SET status = 'resolved', chosen_option = ?, note = ?, resolved_at = ?
		WHERE id = ?
	`, chosenOption, note, now, id)
	if err != nil {
		return nil, err
	}
	return s.FindDecisionByID(id)
}
