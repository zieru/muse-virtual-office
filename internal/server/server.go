package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/zieru/muse-virtual-office/internal/auth"
	"github.com/zieru/muse-virtual-office/internal/config"
	"github.com/zieru/muse-virtual-office/internal/db"
	"github.com/zieru/muse-virtual-office/internal/hub"
	"github.com/zieru/muse-virtual-office/internal/models"
	"github.com/zieru/muse-virtual-office/internal/persona"
	"github.com/zieru/muse-virtual-office/internal/updater"
)

var slugRe = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

type Server struct {
	Version      string
	Config       config.Config
	Store        *db.Store
	Hub          *hub.Hub
	EmbeddedHTML string
	mux          *http.ServeMux
}

func New(version string, cfg config.Config, store *db.Store, h *hub.Hub, embeddedHTML string) *Server {
	s := &Server{
		Version:      version,
		Config:       cfg,
		Store:        store,
		Hub:          h,
		EmbeddedHTML: embeddedHTML,
		mux:          http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) routes() {
	// UI & health
	s.mux.HandleFunc("GET /", s.handleShowUI)
	s.mux.HandleFunc("GET /virtual-office.html", s.handleShowUI)
	s.mux.HandleFunc("GET /up", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.Version})
	})

	// Public version & web auth
	s.mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"app":     "ai-virtual-office",
			"runtime": "go",
			"version": s.Version,
		})
	})
	s.mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	s.mux.HandleFunc("POST /api/auth/setup", s.handleAuthSetup)
	s.mux.HandleFunc("POST /api/auth/login", s.handleAuthLogin)

	// Protected Web Dashboard API
	s.mux.Handle("GET /api/system/version", s.verifyWebAccess(http.HandlerFunc(s.handleSystemVersion)))
	s.mux.Handle("POST /api/system/update", s.verifyWebAccess(http.HandlerFunc(s.handleTriggerUpdate)))
	s.mux.Handle("GET /api/state", s.verifyWebAccess(http.HandlerFunc(s.handleState)))
	s.mux.Handle("GET /api/stream", s.verifyWebAccess(http.HandlerFunc(s.handleStream)))
	s.mux.Handle("POST /api/agents", s.verifyWebAccess(http.HandlerFunc(s.handleCreateAgent)))
	s.mux.Handle("PATCH /api/agents/{slug}", s.verifyWebAccess(http.HandlerFunc(s.handleUpdateAgent)))
	s.mux.Handle("DELETE /api/agents/{slug}", s.verifyWebAccess(http.HandlerFunc(s.handleDeleteAgent)))
	s.mux.Handle("POST /api/agents/{slug}/status", s.verifyWebAccess(http.HandlerFunc(s.handleUpdateStatus)))
	s.mux.Handle("POST /api/agents/{slug}/chat", s.verifyWebAccess(http.HandlerFunc(s.handleSendChat)))
	s.mux.Handle("POST /api/meeting", s.verifyWebAccess(http.HandlerFunc(s.handleToggleMeeting)))
	s.mux.Handle("GET /api/revenue", s.verifyWebAccess(http.HandlerFunc(s.handleListRevenue)))
	s.mux.Handle("POST /api/agents/{slug}/revenue", s.verifyWebAccess(http.HandlerFunc(s.handleWebAddRevenue)))
	s.mux.Handle("GET /api/research", s.verifyWebAccess(http.HandlerFunc(s.handleListResearch)))
	s.mux.Handle("POST /api/research", s.verifyWebAccess(http.HandlerFunc(s.handleWebAddResearch)))
	s.mux.Handle("GET /api/system-logs", s.verifyWebAccess(http.HandlerFunc(s.handleListSystemLogs)))
	s.mux.Handle("GET /api/decisions", s.verifyWebAccess(http.HandlerFunc(s.handleListDecisions)))
	s.mux.Handle("POST /api/decisions/{id}/resolve", s.verifyWebAccess(http.HandlerFunc(s.handleResolveDecision)))

	// Protected AI Agent API (/api/agent/* and backward-compatible /api/muse/* aliases)
	for _, prefix := range []string{"/api/agent", "/api/muse"} {
		s.mux.Handle("POST "+prefix+"/event", s.verifyVOfficeKey(http.HandlerFunc(s.handleIngestEvent)))
		s.mux.Handle("GET "+prefix+"/inbox", s.verifyVOfficeKey(http.HandlerFunc(s.handlePollInbox)))
		s.mux.Handle("POST "+prefix+"/reply", s.verifyVOfficeKey(http.HandlerFunc(s.handlePostReply)))
		s.mux.Handle("GET "+prefix+"/roster", s.verifyVOfficeKey(http.HandlerFunc(s.handleRoster)))
		s.mux.Handle("POST "+prefix+"/message", s.verifyVOfficeKey(http.HandlerFunc(s.handleSendPeerMessage)))
		s.mux.Handle("POST "+prefix+"/revenue", s.verifyVOfficeKey(http.HandlerFunc(s.handleAgentRevenue)))
		s.mux.Handle("GET "+prefix+"/revenue", s.verifyVOfficeKey(http.HandlerFunc(s.handleListRevenue)))
		s.mux.Handle("POST "+prefix+"/research", s.verifyVOfficeKey(http.HandlerFunc(s.handleAgentResearch)))
		s.mux.Handle("GET "+prefix+"/research", s.verifyVOfficeKey(http.HandlerFunc(s.handleListResearch)))
		s.mux.Handle("POST "+prefix+"/system-log", s.verifyVOfficeKey(http.HandlerFunc(s.handleAgentSystemLog)))
		s.mux.Handle("GET "+prefix+"/system-logs", s.verifyVOfficeKey(http.HandlerFunc(s.handleListSystemLogs)))
		s.mux.Handle("POST "+prefix+"/decision", s.verifyVOfficeKey(http.HandlerFunc(s.handleAgentDecision)))
		s.mux.Handle("GET "+prefix+"/decisions", s.verifyVOfficeKey(http.HandlerFunc(s.handleListDecisions)))
		s.mux.Handle("GET "+prefix+"/stream", s.verifyVOfficeKey(http.HandlerFunc(s.handleStream)))
	}
}

func (s *Server) handleShowUI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/virtual-office.html" {
		http.NotFound(w, r)
		return
	}
	html := s.EmbeddedHTML
	if s.Config.UseExternalHTML || s.Config.AppDebug {
		extPath := filepath.Join(s.Config.PublicDir, "virtual-office.html")
		if b, err := os.ReadFile(extPath); err == nil {
			html = string(b)
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(html))
}

func (s *Server) verifyWebAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		activePW := s.Hub.ActiveWebPassword(s.Config.WebPassword)
		if activePW == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"ok":             false,
				"auth_required":  true,
				"setup_required": true,
				"message":        "Password akses web belum diset. Silakan set password terlebih dahulu.",
			})
			return
		}

		expected := auth.DeriveWebToken(activePW, s.Config.APIKey)
		candidate := strings.TrimSpace(r.Header.Get("X-VOffice-Web-Token"))
		if candidate == "" {
			candidate = strings.TrimSpace(r.URL.Query().Get("web_token"))
		}
		if candidate != "" && auth.ConstantTimeEq(candidate, expected) {
			next.ServeHTTP(w, r)
			return
		}

		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"ok":             false,
			"auth_required":  true,
			"setup_required": false,
			"message":        "Password akses web tidak valid atau sesi terkunci.",
		})
	})
}

func (s *Server) verifyVOfficeKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expected := strings.TrimSpace(s.Config.APIKey)
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		bearer := ""
		if after, ok := strings.CutPrefix(authHeader, "Bearer "); ok {
			bearer = strings.TrimSpace(after)
		} else if after, ok := strings.CutPrefix(authHeader, "bearer "); ok {
			bearer = strings.TrimSpace(after)
		}
		headerKey := strings.TrimSpace(r.Header.Get("X-VOffice-Key"))

		if expected != "" && (bearer == expected || headerKey == expected) {
			next.ServeHTTP(w, r)
			return
		}

		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"ok":      false,
			"message": "Unauthorized: invalid or missing Virtual Office API key",
		})
	})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	activePW := s.Hub.ActiveWebPassword(s.Config.WebPassword)
	configured := activePW != ""
	authenticated := false

	if configured {
		expected := auth.DeriveWebToken(activePW, s.Config.APIKey)
		candidate := strings.TrimSpace(r.Header.Get("X-VOffice-Web-Token"))
		if candidate == "" {
			candidate = strings.TrimSpace(r.URL.Query().Get("web_token"))
		}
		authenticated = candidate != "" && auth.ConstantTimeEq(candidate, expected)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"configured":    configured,
		"authenticated": authenticated,
	})
}

func (s *Server) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	if s.Hub.ActiveWebPassword(s.Config.WebPassword) != "" {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok":    false,
			"error": "Password akses web sudah diatur sebelumnya. Gunakan form login.",
		})
		return
	}

	var input struct {
		Password        string  `json:"password"`
		ConfirmPassword *string `json:"confirm_password"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "Payload tidak valid."})
		return
	}

	pw := strings.TrimSpace(input.Password)
	if len([]rune(pw)) < 4 || len([]rune(pw)) > 128 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "Password harus 4-128 karakter."})
		return
	}
	if strings.ContainsAny(pw, "\r\n") {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "Password tidak boleh mengandung baris baru."})
		return
	}
	if input.ConfirmPassword != nil && strings.TrimSpace(*input.ConfirmPassword) != pw {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "Konfirmasi password tidak cocok."})
		return
	}

	persisted := false
	if envPath := strings.TrimSpace(s.Config.EnvFile); envPath != "" {
		if err := auth.PersistEnvVar(envPath, "VOFFICE_WEB_PASSWORD", pw); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		persisted = true
	}

	s.Hub.SetWebPassword(pw)
	token := auth.DeriveWebToken(pw, s.Config.APIKey)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"configured":    true,
		"authenticated": true,
		"persisted_env": persisted,
		"token":         token,
	})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	activePW := s.Hub.ActiveWebPassword(s.Config.WebPassword)
	if activePW == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":             false,
			"setup_required": true,
			"error":          "Password akses web belum diatur.",
		})
		return
	}

	var input struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "Password wajib diisi."})
		return
	}

	if !auth.ConstantTimeEq(strings.TrimSpace(input.Password), activePW) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Password salah."})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"configured":    true,
		"authenticated": true,
		"token":         auth.DeriveWebToken(activePW, s.Config.APIKey),
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	agents, err := s.Store.ListAgents()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	logs, err := s.Store.ListRecentLogs(50)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	recentChats, err := s.Store.ListRecentChats(120)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	chatsByAgent := make(map[string][]models.ChatMessage, len(agents))
	for _, a := range agents {
		chatsByAgent[a.Slug] = []models.ChatMessage{}
	}
	for i := len(recentChats) - 1; i >= 0; i-- {
		m := recentChats[i]
		chatsByAgent[m.AgentSlug] = append(chatsByAgent[m.AgentSlug], m)
	}

	earnedUSD, potentialUSD, _ := s.Store.RevenueTotals()
	revEvents, _ := s.Store.ListRevenueEvents("", 30)
	researchNotes, _ := s.Store.ListResearchNotes("", "", 30)
	systemLogs, _ := s.Store.ListSystemLogs(40)
	decisions, _ := s.Store.ListDecisions("", 30)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"version":         s.Version,
		"agents":          agents,
		"logs":            logs,
		"chats":           chatsByAgent,
		"meeting_active":  s.Hub.IsMeetingActive(),
		"meeting_summary": s.Hub.MeetingSummary(),
		"online_agents":   s.Hub.OnlineAgents(),
		"revenue_totals": map[string]float64{
			"earned_usd":    earnedUSD,
			"potential_usd": potentialUSD,
		},
		"revenue_events": revEvents,
		"research_notes": researchNotes,
		"system_logs":    systemLogs,
		"decisions":      decisions,
	})
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, cancel := s.Hub.Subscribe()
	defer cancel()

	writeSSE(w, flusher, "connected", map[string]any{
		"ok":             true,
		"version":        s.Version,
		"meeting_active": s.Hub.IsMeetingActive(),
		"online_agents":  s.Hub.OnlineAgents(),
	})

	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			_, _ = w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		case evt, open := <-ch:
			if !open {
				return
			}
			writeSSE(w, flusher, evt.Kind, evt.Data)
		}
	}
}

func (s *Server) handleCreateAgent(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Slug        string   `json:"slug"`
		Name        string   `json:"name"`
		Role        *string  `json:"role"`
		Jobdescs    []string `json:"jobdescs"`
		Room        *string  `json:"room"`
		IsManager   *bool    `json:"is_manager"`
		AvatarColor *string  `json:"avatar_color"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(input.Slug))
	name := strings.TrimSpace(input.Name)
	if !slugRe.MatchString(slug) || name == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "Slug dan nama wajib diisi."})
		return
	}

	isManager := input.IsManager != nil && *input.IsManager
	defaultRoom := "ops"
	if isManager {
		defaultRoom = "command"
	}
	homeRoom := defaultRoom
	if input.Room != nil && strings.TrimSpace(*input.Room) != "" {
		homeRoom = persona.NormalizeRoom(*input.Room)
	}

	var jobList []string
	if input.Jobdescs != nil {
		jobList = persona.CleanJobdescs(input.Jobdescs)
	} else if input.Role != nil && strings.TrimSpace(*input.Role) != "" {
		jobList = []string{strings.TrimSpace(*input.Role)}
	}
	jobRaw := persona.EncodeJobdescs(jobList)
	role := persona.RoleFromJobdescs(jobList, isManager)
	if input.Role != nil && strings.TrimSpace(*input.Role) != "" {
		role = strings.TrimSpace(*input.Role)
	}
	color := persona.PickColor(slug)
	if input.AvatarColor != nil && strings.TrimSpace(*input.AvatarColor) != "" {
		color = strings.TrimSpace(*input.AvatarColor)
	}

	if isManager {
		s.demoteOthers(slug)
	}

	existing, err := s.Store.FindAgentBySlug(slug)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	var agent models.Agent
	if existing != nil {
		existing.Name = name
		existing.Role = role
		existing.JobdescsRaw = jobRaw
		existing.HomeRoom = homeRoom
		existing.CurrentRoom = homeRoom
		existing.IsManager = isManager
		existing.AvatarColor = color
		agent, err = s.Store.UpdateAgent(*existing)
	} else {
		agent, err = s.Store.CreateAgent(models.Agent{
			Slug:          slug,
			Name:          name,
			Role:          role,
			JobdescsRaw:   jobRaw,
			HomeRoom:      homeRoom,
			CurrentRoom:   homeRoom,
			Status:        "idle",
			CurrentTask:   "Standby menunggu command",
			Progress:      0,
			ThoughtBubble: "Siap bertugas",
			IsManager:     isManager,
			AvatarColor:   color,
		})
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	mgrTag := ""
	if agent.IsManager {
		mgrTag = " [Manager]"
	}
	logEntry, _ := s.Store.CreateLog(models.ActivityLog{
		AgentSlug: agent.Slug,
		EventType: "agent_registered",
		ToRoom:    &agent.CurrentRoom,
		Status:    agent.Status,
		Progress:  agent.Progress,
		Message:   fmt.Sprintf("%s%s bergabung di %s (%d jobdesc).", agent.Name, mgrTag, persona.RoomLabel(agent.CurrentRoom), max(1, len(agent.Jobdescs))),
	})

	s.Hub.Emit("agent_updated", map[string]any{"agent": agent})
	s.Hub.Emit("log_added", map[string]any{"log": logEntry})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "agent": agent, "log": logEntry})
}

func (s *Server) handleUpdateAgent(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(strings.TrimSpace(r.PathValue("slug")))
	existing, err := s.Store.FindAgentBySlug(slug)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if existing == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Agent tidak ditemukan."})
		return
	}

	var input struct {
		Name        *string  `json:"name"`
		Role        *string  `json:"role"`
		Jobdescs    []string `json:"jobdescs"`
		Room        *string  `json:"room"`
		IsManager   *bool    `json:"is_manager"`
		AvatarColor *string  `json:"avatar_color"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}

	if input.IsManager != nil && *input.IsManager {
		s.demoteOthers(existing.Slug)
	}
	if input.Name != nil && strings.TrimSpace(*input.Name) != "" {
		existing.Name = strings.TrimSpace(*input.Name)
	}
	if input.IsManager != nil {
		existing.IsManager = *input.IsManager
	}
	if input.Room != nil && strings.TrimSpace(*input.Room) != "" {
		rm := persona.NormalizeRoom(*input.Room)
		existing.HomeRoom = rm
		existing.CurrentRoom = rm
	}
	if input.Jobdescs != nil {
		cleaned := persona.CleanJobdescs(input.Jobdescs)
		existing.JobdescsRaw = persona.EncodeJobdescs(cleaned)
		if input.Role == nil || strings.TrimSpace(*input.Role) == "" {
			existing.Role = persona.RoleFromJobdescs(cleaned, existing.IsManager)
		}
	}
	if input.Role != nil && strings.TrimSpace(*input.Role) != "" {
		existing.Role = strings.TrimSpace(*input.Role)
	}
	if input.AvatarColor != nil && strings.TrimSpace(*input.AvatarColor) != "" {
		existing.AvatarColor = strings.TrimSpace(*input.AvatarColor)
	}

	updated, err := s.Store.UpdateAgent(*existing)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	jobText := strings.Join(updated.Jobdescs, ", ")
	if jobText == "" {
		jobText = updated.Role
	}
	logEntry, _ := s.Store.CreateLog(models.ActivityLog{
		AgentSlug: updated.Slug,
		EventType: "agent_updated",
		ToRoom:    &updated.CurrentRoom,
		Status:    updated.Status,
		Progress:  updated.Progress,
		Message:   fmt.Sprintf("Profil & jobdesc %s diperbarui (%s).", updated.Name, jobText),
	})

	s.Hub.Emit("agent_updated", map[string]any{"agent": updated})
	s.Hub.Emit("log_added", map[string]any{"log": logEntry})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "agent": updated, "log": logEntry})
}

func (s *Server) handleDeleteAgent(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(strings.TrimSpace(r.PathValue("slug")))
	existing, err := s.Store.FindAgentBySlug(slug)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if existing == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Agent tidak ditemukan."})
		return
	}
	if err := s.Store.DeleteAgentBySlug(slug); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	s.Hub.Emit("agent_removed", map[string]any{"slug": slug, "name": existing.Name})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": slug})
}

func (s *Server) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(strings.TrimSpace(r.PathValue("slug")))
	existing, err := s.Store.FindAgentBySlug(slug)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if existing == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Agent tidak ditemukan."})
		return
	}

	var input struct {
		Status    string  `json:"status"`
		Room      *string `json:"room"`
		Task      *string `json:"task"`
		Progress  *int64  `json:"progress"`
		Thought   *string `json:"thought"`
		IsManager *bool   `json:"is_manager"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}
	status := strings.ToLower(strings.TrimSpace(input.Status))
	if status != "working" && status != "idle" && status != "need_approval" && status != "offline" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "Status tidak valid."})
		return
	}

	if input.IsManager != nil && *input.IsManager {
		s.demoteOthers(existing.Slug)
	}

	prevRoom := existing.CurrentRoom
	if input.Room != nil && strings.TrimSpace(*input.Room) != "" {
		existing.CurrentRoom = persona.NormalizeRoom(*input.Room)
	}
	existing.Status = status
	if input.Task != nil {
		existing.CurrentTask = *input.Task
	}
	if input.Progress != nil {
		existing.Progress = max(0, min(100, *input.Progress))
	}
	if input.IsManager != nil {
		existing.IsManager = *input.IsManager
	}
	if input.Thought != nil {
		existing.ThoughtBubble = *input.Thought
	} else {
		switch status {
		case "idle":
			existing.ThoughtBubble = "Standby..."
		case "need_approval":
			existing.ThoughtBubble = "Butuh approval Anda!"
		case "offline":
			existing.ThoughtBubble = "Offline"
		}
	}

	updated, err := s.Store.UpdateAgent(*existing)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	msg := fmt.Sprintf("%s berstatus %s — %s (%d%%)", updated.Name, persona.StatusLabel(status), updated.CurrentTask, updated.Progress)
	if prevRoom != updated.CurrentRoom {
		msg = fmt.Sprintf("%s berpindah ke %s (%s) — %s (%d%%)", updated.Name, persona.RoomLabel(updated.CurrentRoom), persona.StatusLabel(status), updated.CurrentTask, updated.Progress)
	}

	logEntry, _ := s.Store.CreateLog(models.ActivityLog{
		AgentSlug: updated.Slug,
		EventType: "status_changed",
		FromRoom:  &prevRoom,
		ToRoom:    &updated.CurrentRoom,
		Status:    updated.Status,
		Progress:  updated.Progress,
		Message:   msg,
	})

	s.Hub.Emit("agent_updated", map[string]any{"agent": updated})
	s.Hub.Emit("log_added", map[string]any{"log": logEntry})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "agent": updated, "log": logEntry})
}

func (s *Server) handleToggleMeeting(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Active bool `json:"active"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}

	agents, err := s.Store.ListAgents()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	updatedAgents := make([]models.Agent, 0, len(agents))
	for _, a := range agents {
		if input.Active {
			a.CurrentRoom = "command"
			a.ThoughtBubble = "Menuju Command & Meeting..."
		} else {
			a.CurrentRoom = a.HomeRoom
			a.ThoughtBubble = a.CurrentTask
		}
		ua, err := s.Store.UpdateAgent(a)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		updatedAgents = append(updatedAgents, ua)
	}

	var summaryPtr *string
	if input.Active {
		sum := persona.BuildMeetingSummary(updatedAgents)
		summaryPtr = &sum
	}
	s.Hub.SetMeeting(input.Active, summaryPtr)

	evtType := "meeting_ended"
	logMsg := "Meeting selesai: seluruh agent kembali ke zona kerja masing-masing."
	if input.Active {
		evtType = "meeting_called"
		logMsg = "Panggil Meeting diaktifkan: seluruh agent berkumpul di Command & Meeting."
	}
	leadSlug := "system"
	if len(updatedAgents) > 0 {
		leadSlug = updatedAgents[0].Slug
	}
	cmdRoom := "command"
	logEntry, _ := s.Store.CreateLog(models.ActivityLog{
		AgentSlug: leadSlug,
		EventType: evtType,
		ToRoom:    &cmdRoom,
		Status:    "working",
		Progress:  100,
		Message:   logMsg,
	})

	for _, a := range updatedAgents {
		s.Hub.Emit("agent_updated", map[string]any{"agent": a})
	}
	s.Hub.Emit("meeting_toggled", map[string]any{
		"active":  input.Active,
		"summary": summaryPtr,
		"agents":  updatedAgents,
	})
	s.Hub.Emit("log_added", map[string]any{"log": logEntry})

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"meeting_active": input.Active,
		"summary":        summaryPtr,
		"agents":         updatedAgents,
		"log":            logEntry,
	})
}

func (s *Server) handleSendChat(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(strings.TrimSpace(r.PathValue("slug")))
	agent, err := s.Store.FindAgentBySlug(slug)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if agent == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Agent tidak ditemukan."})
		return
	}

	var input struct {
		Message    string  `json:"message"`
		SenderName *string `json:"sender_name"`
	}
	if err := decodeJSON(r, &input); err != nil || strings.TrimSpace(input.Message) == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "Pesan wajib diisi."})
		return
	}

	senderName := "Commander"
	if input.SenderName != nil && strings.TrimSpace(*input.SenderName) != "" {
		senderName = strings.TrimSpace(*input.SenderName)
	}

	userMsg, err := s.Store.CreateChatMessage(models.ChatMessage{
		AgentSlug:   agent.Slug,
		Sender:      "user",
		SenderName:  senderName,
		Message:     input.Message,
		ReplyStatus: "pending",
		HopCount:    0,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	logEntry, _ := s.Store.CreateLog(models.ActivityLog{
		AgentSlug: agent.Slug,
		EventType: "command_sent",
		ToRoom:    &agent.CurrentRoom,
		Status:    agent.Status,
		Progress:  agent.Progress,
		Message:   fmt.Sprintf("Command ke %s: \"%s\"", agent.Name, truncate(input.Message, 80)),
	})

	s.Hub.Emit("chat_message", map[string]any{"message": userMsg})
	s.Hub.Emit("log_added", map[string]any{"log": logEntry})

	if s.Hub.IsAgentOnline(agent.Slug) && s.Config.ChatHandoffMS > 0 {
		ch := s.Hub.RegisterWaiter(userMsg.ID)
		timer := time.NewTimer(time.Duration(s.Config.ChatHandoffMS) * time.Millisecond)
		select {
		case <-ch:
			timer.Stop()
		case <-timer.C:
		}
		s.Hub.ClearWaiter(userMsg.ID)

		if refreshed, _ := s.Store.FindChatMessage(userMsg.ID); refreshed != nil && refreshed.ReplyStatus == "answered" {
			reply, _ := s.Store.FindLatestReplyFor(userMsg.ID)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"source":       "agent_live",
				"user_message": refreshed,
				"agent_reply":  reply,
			})
			return
		}
	}

	if gwReply := s.tryGatewayReply(*agent, input.Message); gwReply != "" {
		_ = s.Store.MarkChatAnswered(userMsg.ID)
		userMsg.ReplyStatus = "answered"
		agentReply, _ := s.Store.CreateChatMessage(models.ChatMessage{
			AgentSlug:   agent.Slug,
			Sender:      "agent",
			SenderName:  agent.Name,
			Message:     gwReply,
			ReplyStatus: "answered",
			InReplyTo:   &userMsg.ID,
		})
		s.Hub.Emit("chat_message", map[string]any{"message": agentReply})
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"source":       "gateway",
			"user_message": userMsg,
			"agent_reply":  agentReply,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"source":       "queued",
		"user_message": userMsg,
		"agent_reply":  nil,
		"queued_note":  fmt.Sprintf("Command #%d masuk antrean inbox untuk %s.", userMsg.ID, agent.Name),
	})
}

func (s *Server) handleSystemVersion(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("force") == "1" || r.URL.Query().Get("force") == "true" {
		s.Hub.ClearReleaseCache()
	}

	if cached := s.Hub.CachedRelease(); cached != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"current_version":  s.Version,
			"latest_version":   cached.LatestVersion,
			"update_available": updater.IsNewerVersion(s.Version, cached.LatestVersion),
			"can_self_update":  true,
			"release_url":      cached.ReleaseURL,
			"github_repo":      s.Config.GitHubRepo,
		})
		return
	}

	if rel, err := updater.FetchLatestRelease(s.Config.GitHubRepo); err == nil {
		cached := s.Hub.SetCachedRelease(rel.TagName, rel.HTMLURL)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"current_version":  s.Version,
			"latest_version":   cached.LatestVersion,
			"update_available": updater.IsNewerVersion(s.Version, cached.LatestVersion),
			"can_self_update":  true,
			"release_url":      cached.ReleaseURL,
			"github_repo":      s.Config.GitHubRepo,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"current_version":  s.Version,
		"latest_version":   s.Version,
		"update_available": false,
		"can_self_update":  true,
		"release_url":      fmt.Sprintf("https://github.com/%s/releases", s.Config.GitHubRepo),
		"github_repo":      s.Config.GitHubRepo,
	})
}

func (s *Server) handleTriggerUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.Hub.TryBeginUpdate() {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "Proses update sedang berjalan."})
		return
	}

	outcome, err := updater.PerformSelfUpdate(s.Version, s.Config.GitHubRepo)
	if err != nil {
		s.Hub.EndUpdate()
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	if !outcome.Updated {
		s.Hub.EndUpdate()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":              true,
			"updated":         false,
			"current_version": outcome.From,
			"latest_version":  outcome.To,
			"message":         "Sudah menjalankan versi terbaru.",
		})
		return
	}

	s.Hub.ClearReleaseCache()
	s.Hub.Emit("system_updating", map[string]any{
		"from":        outcome.From,
		"to":          outcome.To,
		"release_url": outcome.ReleaseURL,
	})
	updater.ScheduleInPlaceRestart()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"updated":     true,
		"restarting":  true,
		"from":        outcome.From,
		"to":          outcome.To,
		"release_url": outcome.ReleaseURL,
		"message":     "Update berhasil diunduh & dimigrasi. Server sedang restart otomatis...",
	})
}

func (s *Server) handleRoster(w http.ResponseWriter, r *http.Request) {
	agents, err := s.Store.ListAgents()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	out := make([]models.TeammateSummary, 0, len(agents))
	for _, a := range agents {
		out = append(out, persona.TeammateSummary(a, s.Hub.IsAgentOnline(a.Slug)))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(out), "agents": out})
}

func (s *Server) handleIngestEvent(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Agent       string   `json:"agent"`
		Name        *string  `json:"name"`
		Role        *string  `json:"role"`
		Jobdescs    []string `json:"jobdescs"`
		IsManager   *bool    `json:"is_manager"`
		AvatarColor *string  `json:"avatar_color"`
		Room        *string  `json:"room"`
		Status      *string  `json:"status"`
		Task        *string  `json:"task"`
		Progress    *int64   `json:"progress"`
		Thought     *string  `json:"thought"`
		Log           *string  `json:"log"`
		EventType     *string  `json:"event_type"`
		RevenueAmount *float64 `json:"revenue_amount"`
		RevenueStatus *string  `json:"revenue_status"`
		RevenueTitle  *string  `json:"revenue_title"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(input.Agent))
	if !slugRe.MatchString(slug) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "Agent slug tidak valid."})
		return
	}

	s.Hub.TouchAgentHeartbeat(slug)
	if input.IsManager != nil && *input.IsManager {
		s.demoteOthers(slug)
	}

	existing, err := s.Store.FindAgentBySlug(slug)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	var agent models.Agent
	var fromRoom *string

	if existing != nil {
		prev := existing.CurrentRoom
		fromRoom = &prev
		if input.Room != nil && strings.TrimSpace(*input.Room) != "" {
			existing.CurrentRoom = persona.NormalizeRoom(*input.Room)
		}
		if input.IsManager != nil {
			existing.IsManager = *input.IsManager
		}
		if input.Name != nil && strings.TrimSpace(*input.Name) != "" {
			existing.Name = strings.TrimSpace(*input.Name)
		}
		if input.Jobdescs != nil {
			cleaned := persona.CleanJobdescs(input.Jobdescs)
			existing.JobdescsRaw = persona.EncodeJobdescs(cleaned)
			if input.Role == nil || strings.TrimSpace(*input.Role) == "" {
				existing.Role = persona.RoleFromJobdescs(cleaned, existing.IsManager)
			}
		}
		if input.Role != nil && strings.TrimSpace(*input.Role) != "" {
			existing.Role = strings.TrimSpace(*input.Role)
		}
		if input.Status != nil && strings.TrimSpace(*input.Status) != "" {
			existing.Status = strings.ToLower(strings.TrimSpace(*input.Status))
		}
		if input.Task != nil {
			existing.CurrentTask = *input.Task
		}
		if input.Progress != nil {
			existing.Progress = max(0, min(100, *input.Progress))
		}
		if input.Thought != nil {
			existing.ThoughtBubble = *input.Thought
		} else {
			existing.ThoughtBubble = existing.CurrentTask
		}
		if input.AvatarColor != nil && strings.TrimSpace(*input.AvatarColor) != "" {
			existing.AvatarColor = strings.TrimSpace(*input.AvatarColor)
		}
		agent, err = s.Store.UpdateAgent(*existing)
	} else {
		isMgr := input.IsManager != nil && *input.IsManager
		toRoom := "ops"
		if isMgr {
			toRoom = "command"
		}
		if input.Room != nil && strings.TrimSpace(*input.Room) != "" {
			toRoom = persona.NormalizeRoom(*input.Room)
		}
		name := slug
		if input.Name != nil && strings.TrimSpace(*input.Name) != "" {
			name = strings.TrimSpace(*input.Name)
		}
		var jobList []string
		if input.Jobdescs != nil {
			jobList = persona.CleanJobdescs(input.Jobdescs)
		} else if input.Role != nil && strings.TrimSpace(*input.Role) != "" {
			jobList = []string{strings.TrimSpace(*input.Role)}
		}
		role := persona.RoleFromJobdescs(jobList, isMgr)
		if input.Role != nil && strings.TrimSpace(*input.Role) != "" {
			role = strings.TrimSpace(*input.Role)
		}
		status := "working"
		if input.Status != nil && strings.TrimSpace(*input.Status) != "" {
			status = strings.ToLower(strings.TrimSpace(*input.Status))
		}
		task := fmt.Sprintf("%s aktif mengerjakan tugas", name)
		if input.Task != nil && strings.TrimSpace(*input.Task) != "" {
			task = *input.Task
		}
		progress := int64(10)
		if input.Progress != nil {
			progress = max(0, min(100, *input.Progress))
		}
		thought := task
		if input.Thought != nil {
			thought = *input.Thought
		}
		color := persona.PickColor(slug)
		if input.AvatarColor != nil && strings.TrimSpace(*input.AvatarColor) != "" {
			color = strings.TrimSpace(*input.AvatarColor)
		}
		agent, err = s.Store.CreateAgent(models.Agent{
			Slug:          slug,
			Name:          name,
			Role:          role,
			JobdescsRaw:   persona.EncodeJobdescs(jobList),
			HomeRoom:      toRoom,
			CurrentRoom:   toRoom,
			Status:        status,
			CurrentTask:   task,
			Progress:      progress,
			ThoughtBubble: thought,
			IsManager:     isMgr,
			AvatarColor:   color,
		})
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	logMsg := fmt.Sprintf("%s di %s — %s (%d%%)", agent.Name, persona.RoomLabel(agent.CurrentRoom), agent.CurrentTask, agent.Progress)
	if input.Log != nil && strings.TrimSpace(*input.Log) != "" {
		logMsg = *input.Log
	}
	evtType := "agent_event"
	if input.EventType != nil && strings.TrimSpace(*input.EventType) != "" {
		evtType = *input.EventType
	}
	var logEntry models.ActivityLog
	if evtType == "system" || (input.Log != nil && isSystemInfraMessage(logMsg)) {
		sysLog, _ := s.Store.CreateSystemLog(models.SystemLog{
			Source:  agent.Slug,
			Level:   "info",
			Message: logMsg,
		})
		s.Hub.Emit("system_log_added", map[string]any{"system_log": sysLog})
	} else {
		logEntry, _ = s.Store.CreateLog(models.ActivityLog{
			AgentSlug: agent.Slug,
			EventType: evtType,
			FromRoom:  fromRoom,
			ToRoom:    &agent.CurrentRoom,
			Status:    agent.Status,
			Progress:  agent.Progress,
			Message:   logMsg,
		})
		s.Hub.Emit("log_added", map[string]any{"log": logEntry})
	}

	if input.RevenueAmount != nil && *input.RevenueAmount > 0 {
		revStatus := "potential"
		if input.RevenueStatus != nil {
			rs := strings.ToLower(strings.TrimSpace(*input.RevenueStatus))
			if rs == "earned" || rs == "potential" {
				revStatus = rs
			}
		}
		revTitle := agent.CurrentTask
		if input.RevenueTitle != nil && strings.TrimSpace(*input.RevenueTitle) != "" {
			revTitle = strings.TrimSpace(*input.RevenueTitle)
		}
		if _, updatedAg, err := s.Store.RecordRevenueEvent(models.RevenueEvent{
			AgentSlug: agent.Slug,
			Title:     revTitle,
			AmountUSD: *input.RevenueAmount,
			Status:    revStatus,
		}); err == nil && updatedAg != nil {
			agent = *updatedAg
			s.Hub.Emit("revenue_added", map[string]any{
				"agent_slug": agent.Slug,
				"amount_usd": *input.RevenueAmount,
				"status":     revStatus,
				"title":      revTitle,
			})
		}
	}

	s.Hub.Emit("agent_updated", map[string]any{"agent": agent})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "agent": agent, "log": logEntry})
}

func (s *Server) handleSendPeerMessage(w http.ResponseWriter, r *http.Request) {
	var input struct {
		FromAgent string  `json:"from_agent"`
		ToAgent   string  `json:"to_agent"`
		Message   string  `json:"message"`
		Kind      *string `json:"kind"`
		InReplyTo *int64  `json:"in_reply_to"`
		NoReply   bool    `json:"no_reply"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}
	fromSlug := strings.ToLower(strings.TrimSpace(input.FromAgent))
	toSlug := strings.ToLower(strings.TrimSpace(input.ToAgent))
	if !slugRe.MatchString(fromSlug) || !slugRe.MatchString(toSlug) || strings.TrimSpace(input.Message) == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "from_agent, to_agent, dan message wajib diisi."})
		return
	}

	s.Hub.TouchAgentHeartbeat(fromSlug)
	sender, err := s.Store.FindAgentBySlug(fromSlug)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if sender == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Agent pengirim tidak ditemukan."})
		return
	}

	var parentHops int64
	if input.InReplyTo != nil {
		if parent, _ := s.Store.FindChatMessage(*input.InReplyTo); parent != nil {
			parentHops = parent.HopCount
		}
	}
	nextHop := parentHops + 1
	maxHops := int64(max(1, s.Config.MaxAgentHops))
	if nextHop > maxHops {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"ok":        false,
			"error":     fmt.Sprintf("Batas interaksi antar-AI (max_hops = %d) tercapai untuk mencegah loop.", maxHops),
			"hop_count": nextHop,
			"max_hops":  maxHops,
		})
		return
	}

	allAgents, err := s.Store.ListAgents()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	var targets []models.Agent
	if toSlug == "all" {
		for _, a := range allAgents {
			if a.Slug != sender.Slug {
				targets = append(targets, a)
			}
		}
	} else {
		if toSlug == sender.Slug {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "Agent tidak dapat mengirim pesan peer ke dirinya sendiri."})
			return
		}
		for _, a := range allAgents {
			if a.Slug == toSlug {
				targets = append(targets, a)
				break
			}
		}
		if len(targets) == 0 {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Agent tujuan tidak ditemukan."})
			return
		}
	}

	kind := "chat"
	if input.Kind != nil && strings.TrimSpace(*input.Kind) != "" {
		k := strings.ToLower(strings.TrimSpace(*input.Kind))
		if k == "delegate" || k == "ask" || k == "report" || k == "chat" {
			kind = k
		}
	}
	replyStatus := "pending"
	if input.NoReply {
		replyStatus = "answered"
	}

	if isSystemInfraMessage(input.Message) {
		sysLog, err := s.Store.CreateSystemLog(models.SystemLog{
			Source:  sender.Slug,
			Level:   "warn",
			Message: strings.TrimSpace(input.Message),
		})
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		s.Hub.Emit("system_log_added", map[string]any{"system_log": sysLog})
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":                  true,
			"routed_to_syslog":    true,
			"system_log":          sysLog,
			"count":               0,
			"messages":            []models.ChatMessage{},
		})
		return
	}

	senderLabel := fmt.Sprintf("%s [%s]", sender.Name, strings.ToUpper(kind))
	created := make([]models.ChatMessage, 0, len(targets))

	for _, target := range targets {
		msg, err := s.Store.CreateChatMessage(models.ChatMessage{
			AgentSlug:   target.Slug,
			Sender:      "peer",
			SenderName:  senderLabel,
			Message:     input.Message,
			ReplyStatus: replyStatus,
			InReplyTo:   input.InReplyTo,
			FromAgent:   &sender.Slug,
			HopCount:    nextHop,
			NoReply:     input.NoReply,
		})
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		logEntry, _ := s.Store.CreateLog(models.ActivityLog{
			AgentSlug: sender.Slug,
			EventType: "peer_message",
			FromRoom:  &sender.CurrentRoom,
			ToRoom:    &target.CurrentRoom,
			Status:    sender.Status,
			Progress:  sender.Progress,
			Message:   fmt.Sprintf("%s → %s [%s]: \"%s\"", sender.Name, target.Name, kind, truncate(input.Message, 90)),
		})
		s.Hub.Emit("chat_message", map[string]any{"message": msg})
		s.Hub.Emit("log_added", map[string]any{"log": logEntry})
		s.Hub.Emit("peer_message", map[string]any{
			"from_agent": sender.Slug,
			"to_agent":   target.Slug,
			"from_name":  sender.Name,
			"to_name":    target.Name,
			"kind":       kind,
			"message":    input.Message,
			"hop_count":  nextHop,
			"max_hops":   maxHops,
			"no_reply":   input.NoReply,
		})
		created = append(created, msg)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"count":     len(created),
		"hop_count": nextHop,
		"max_hops":  maxHops,
		"no_reply":  input.NoReply,
		"messages":  created,
	})
}

func (s *Server) handlePollInbox(w http.ResponseWriter, r *http.Request) {
	filterSlug := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("agent")))
	if filterSlug != "" {
		s.Hub.TouchAgentHeartbeat(filterSlug)
	}

	pending, err := s.Store.ListPendingInbox(filterSlug, 20)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	agents, err := s.Store.ListAgents()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	recentOffice, _ := s.Store.ListRecentLogs(3)
	recentOfficeCompact := persona.CompactActivity(recentOffice, 3)
	maxHops := max(1, s.Config.MaxAgentHops)

	agentMap := make(map[string]models.Agent, len(agents))
	for _, a := range agents {
		agentMap[a.Slug] = a
	}

	items := make([]map[string]any, 0, len(pending))
	for _, msg := range pending {
		ag, ok := agentMap[msg.AgentSlug]
		if !ok {
			continue
		}
		recentLogs, _ := s.Store.ListAgentLogs(ag.Slug, 2)
		teammatesCompact := persona.CompactTeammates(agents, ag.Slug, s.Hub.IsAgentOnline)
		teammates := make([]models.TeammateSummary, 0, len(agents))
		for _, other := range agents {
			if other.Slug != ag.Slug {
				teammates = append(teammates, persona.TeammateSummary(other, s.Hub.IsAgentOnline(other.Slug)))
			}
		}

		items = append(items, map[string]any{
			"message_id":             msg.ID,
			"agent":                  ag.Slug,
			"agent_name":             ag.Name,
			"agent_role":             ag.Role,
			"jobdescs":               persona.EffectiveJobdescs(ag),
			"is_manager":             ag.IsManager,
			"current_room":           ag.CurrentRoom,
			"room_label":             persona.RoomLabel(ag.CurrentRoom),
			"status":                 ag.Status,
			"current_task":           ag.CurrentTask,
			"progress":               ag.Progress,
			"total_earned_usd":       ag.TotalEarnedUSD,
			"potential_usd":          ag.PotentialUSD,
			"sender":                 msg.Sender,
			"from_agent":             msg.FromAgent,
			"hop_count":              msg.HopCount,
			"max_hops":               maxHops,
			"no_reply":               msg.NoReply,
			"system_prompt":          persona.SystemPromptFor(ag, agents, maxHops),
			"user_message":           msg.Message,
			"sender_name":            msg.SenderName,
			"recent_logs":            recentLogs,
			"teammates_compact":      teammatesCompact,
			"recent_office_compact":  recentOfficeCompact,
			"teammates":              teammates,
			"recent_office_activity": recentOffice,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pending": items})
}

func (s *Server) handlePostReply(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Agent     string `json:"agent"`
		Message   string `json:"message"`
		InReplyTo *int64 `json:"in_reply_to"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(input.Agent))
	if !slugRe.MatchString(slug) || strings.TrimSpace(input.Message) == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "agent dan message wajib diisi."})
		return
	}

	s.Hub.TouchAgentHeartbeat(slug)
	agent, err := s.Store.FindAgentBySlug(slug)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if agent == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Agent tidak ditemukan."})
		return
	}

	var originSlug string
	var origHop int64
	var targetRoom string
	var origNoReply bool
	if input.InReplyTo != nil {
		if orig, _ := s.Store.FindChatMessage(*input.InReplyTo); orig != nil {
			origHop = orig.HopCount
			origNoReply = orig.NoReply
			if orig.Sender == "peer" && orig.FromAgent != nil && *orig.FromAgent != agent.Slug {
				originSlug = *orig.FromAgent
				targetRoom = "command"
				if dest, _ := s.Store.FindAgentBySlug(originSlug); dest != nil {
					targetRoom = dest.CurrentRoom
				}
			}
			_ = s.Store.MarkChatAnswered(orig.ID)
		}
	}

	reply, err := s.Store.CreateChatMessage(models.ChatMessage{
		AgentSlug:   agent.Slug,
		Sender:      "agent",
		SenderName:  agent.Name,
		Message:     input.Message,
		ReplyStatus: "answered",
		InReplyTo:   input.InReplyTo,
		FromAgent:   &agent.Slug,
		HopCount:    origHop,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	if input.InReplyTo != nil {
		s.Hub.NotifyReply(*input.InReplyTo)
	}
	s.Hub.Emit("chat_message", map[string]any{"message": reply})

	maxHops := int64(max(1, s.Config.MaxAgentHops))
	var forwarded *models.ChatMessage
	if originSlug != "" && !origNoReply && origHop < maxHops {
		nextHop := origHop + 1
		fwd, err := s.Store.CreateChatMessage(models.ChatMessage{
			AgentSlug:   originSlug,
			Sender:      "peer",
			SenderName:  fmt.Sprintf("%s [REPLY]", agent.Name),
			Message:     input.Message,
			ReplyStatus: "pending",
			InReplyTo:   &reply.ID,
			FromAgent:   &agent.Slug,
			HopCount:    nextHop,
		})
		if err == nil {
			forwarded = &fwd
			logEntry, _ := s.Store.CreateLog(models.ActivityLog{
				AgentSlug: agent.Slug,
				EventType: "peer_message",
				FromRoom:  &agent.CurrentRoom,
				ToRoom:    &targetRoom,
				Status:    agent.Status,
				Progress:  agent.Progress,
				Message:   fmt.Sprintf("%s membalas ke %s: \"%s\"", agent.Name, originSlug, truncate(input.Message, 90)),
			})
			s.Hub.Emit("chat_message", map[string]any{"message": fwd})
			s.Hub.Emit("log_added", map[string]any{"log": logEntry})
			s.Hub.Emit("peer_message", map[string]any{
				"from_agent": agent.Slug,
				"to_agent":   originSlug,
				"from_name":  agent.Name,
				"to_name":    originSlug,
				"kind":       "reply",
				"message":    input.Message,
				"hop_count":  nextHop,
				"max_hops":   maxHops,
			})
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"reply":          reply,
		"peer_forwarded": forwarded,
	})
}

func (s *Server) handleListRevenue(w http.ResponseWriter, r *http.Request) {
	agentSlug := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("agent")))
	events, err := s.Store.ListRevenueEvents(agentSlug, 100)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	earnedUSD, potentialUSD, _ := s.Store.RevenueTotals()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"total_earned_usd": earnedUSD,
		"potential_usd":    potentialUSD,
		"events":           events,
	})
}

func (s *Server) handleWebAddRevenue(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(strings.TrimSpace(r.PathValue("slug")))
	s.recordRevenueForSlug(w, r, slug)
}

func (s *Server) handleAgentRevenue(w http.ResponseWriter, r *http.Request) {
	s.recordRevenueForSlug(w, r, "")
}

func (s *Server) recordRevenueForSlug(w http.ResponseWriter, r *http.Request, forcedSlug string) {
	var input struct {
		Agent     string  `json:"agent"`
		Title     string  `json:"title"`
		AmountUSD float64 `json:"amount_usd"`
		Status    string  `json:"status"`
		Notes     string  `json:"notes"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}
	slug := forcedSlug
	if slug == "" {
		slug = strings.ToLower(strings.TrimSpace(input.Agent))
	}
	title := strings.TrimSpace(input.Title)
	if !slugRe.MatchString(slug) || title == "" || input.AmountUSD <= 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "agent, title, dan amount_usd > 0 wajib diisi."})
		return
	}
	status := strings.ToLower(strings.TrimSpace(input.Status))
	if status != "potential" {
		status = "earned"
	}

	ag, err := s.Store.FindAgentBySlug(slug)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if ag == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Agent tidak ditemukan."})
		return
	}

	ev, updatedAg, err := s.Store.RecordRevenueEvent(models.RevenueEvent{
		AgentSlug: slug,
		Title:     title,
		AmountUSD: input.AmountUSD,
		Status:    status,
		Notes:     strings.TrimSpace(input.Notes),
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	s.Hub.TouchAgentHeartbeat(slug)
	label := "Potensi Bounty"
	if status == "earned" {
		label = "Bounty Cair"
	}
	logEntry, _ := s.Store.CreateLog(models.ActivityLog{
		AgentSlug: slug,
		EventType: "revenue_" + status,
		ToRoom:    &updatedAg.CurrentRoom,
		Status:    updatedAg.Status,
		Progress:  updatedAg.Progress,
		Message:   fmt.Sprintf("%s mencatat %s %s USD — %s", updatedAg.Name, label, formatUSD(input.AmountUSD), title),
	})

	earnedUSD, potentialUSD, _ := s.Store.RevenueTotals()
	s.Hub.Emit("agent_updated", map[string]any{"agent": updatedAg})
	s.Hub.Emit("log_added", map[string]any{"log": logEntry})
	s.Hub.Emit("revenue_added", map[string]any{
		"event":            ev,
		"agent_slug":       slug,
		"amount_usd":       input.AmountUSD,
		"status":           status,
		"title":            title,
		"total_earned_usd": earnedUSD,
		"potential_usd":    potentialUSD,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"event":            ev,
		"agent":            updatedAg,
		"total_earned_usd": earnedUSD,
		"potential_usd":    potentialUSD,
	})
}

func (s *Server) handleListResearch(w http.ResponseWriter, r *http.Request) {
	agentSlug := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("agent")))
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	notes, err := s.Store.ListResearchNotes(agentSlug, q, 60)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(notes), "notes": notes})
}

func (s *Server) handleWebAddResearch(w http.ResponseWriter, r *http.Request) {
	s.createResearchNote(w, r)
}

func (s *Server) handleAgentResearch(w http.ResponseWriter, r *http.Request) {
	s.createResearchNote(w, r)
}

func (s *Server) createResearchNote(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Agent     string `json:"agent"`
		Title     string `json:"title"`
		Summary   string `json:"summary"`
		Tags      string `json:"tags"`
		SourceURL string `json:"source_url"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(input.Agent))
	title := strings.TrimSpace(input.Title)
	summary := strings.TrimSpace(input.Summary)
	if !slugRe.MatchString(slug) || title == "" || summary == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "agent, title, dan summary wajib diisi."})
		return
	}

	note, err := s.Store.CreateResearchNote(models.ResearchNote{
		AgentSlug: slug,
		Title:     title,
		Summary:   summary,
		Tags:      strings.TrimSpace(input.Tags),
		SourceURL: strings.TrimSpace(input.SourceURL),
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	s.Hub.TouchAgentHeartbeat(slug)
	logEntry, _ := s.Store.CreateLog(models.ActivityLog{
		AgentSlug: slug,
		EventType: "research_saved",
		Status:    "working",
		Progress:  100,
		Message:   fmt.Sprintf("Arsip riset (%s): %s", slug, truncate(title, 80)),
	})

	s.Hub.Emit("research_added", map[string]any{"note": note})
	s.Hub.Emit("log_added", map[string]any{"log": logEntry})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "note": note, "log": logEntry})
}

func (s *Server) demoteOthers(exceptSlug string) {
	demoted, _ := s.Store.DemoteOtherManagers(exceptSlug)
	for _, other := range demoted {
		s.Hub.Emit("agent_updated", map[string]any{"agent": other})
	}
}

func (s *Server) tryGatewayReply(agent models.Agent, userMsg string) string {
	url := strings.TrimSpace(s.Config.GatewayURL)
	if url == "" {
		return ""
	}
	agents, _ := s.Store.ListAgents()
	bodyBytes, _ := json.Marshal(map[string]any{
		"model": s.Config.GatewayModel,
		"messages": []map[string]string{
			{"role": "system", "content": persona.SystemPromptFor(agent, agents, max(1, s.Config.MaxAgentHops))},
			{"role": "user", "content": userMsg},
		},
	})
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/json")
	if s.Config.GatewayAPIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.Config.GatewayAPIKey)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ""
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil || len(parsed.Choices) == 0 {
		return ""
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event string, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
	flusher.Flush()
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dst)
}

func truncate(s string, maxChars int) string {
	runes := []rune(s)
	if len(runes) <= maxChars {
		return s
	}
	return string(runes[:maxChars]) + "…"
}

func formatUSD(amount float64) string {
	if amount == 0 {
		return "$0.00"
	}
	if amount >= 0.01 {
		return fmt.Sprintf("$%.2f", amount)
	}
	s := strconv.FormatFloat(amount, 'f', 8, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return "$" + s
}

func isSystemInfraMessage(msg string) bool {
	lower := strings.ToLower(strings.TrimSpace(msg))
	if lower == "" {
		return false
	}
	if strings.HasPrefix(lower, "[system]") || strings.HasPrefix(lower, "[syslog]") {
		return true
	}
	infraPatterns := []string{
		"bridge virtual office sempat mati",
		"dinyalakan lagi lewat supervisor",
		"supervisor masih mati",
		"interval cron",
		"vm diganti",
		"watchdog",
		"supervisor restart",
	}
	for _, pat := range infraPatterns {
		if strings.Contains(lower, pat) {
			return true
		}
	}
	return false
}

func (s *Server) handleAgentSystemLog(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Source  string `json:"source"`
		Level   string `json:"level"`
		Message string `json:"message"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}
	msg := strings.TrimSpace(input.Message)
	if msg == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "message wajib diisi."})
		return
	}
	lvl := strings.ToLower(strings.TrimSpace(input.Level))
	if lvl != "warn" && lvl != "error" {
		lvl = "info"
	}
	src := strings.TrimSpace(input.Source)
	if src == "" {
		src = "system"
	}
	sysLog, err := s.Store.CreateSystemLog(models.SystemLog{
		Source:  src,
		Level:   lvl,
		Message: msg,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.Hub.Emit("system_log_added", map[string]any{"system_log": sysLog})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "system_log": sysLog})
}

func (s *Server) handleListSystemLogs(w http.ResponseWriter, r *http.Request) {
	limit := 40
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	logs, err := s.Store.ListSystemLogs(limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(logs), "system_logs": logs})
}

func (s *Server) handleAgentDecision(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Agent   string   `json:"agent"`
		Title   string   `json:"title"`
		Summary string   `json:"summary"`
		Options []string `json:"options"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(input.Agent))
	title := strings.TrimSpace(input.Title)
	if !slugRe.MatchString(slug) || title == "" || len(input.Options) == 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "agent, title, dan minimal 1 option wajib diisi."})
		return
	}
	ag, err := s.Store.FindAgentBySlug(slug)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if ag == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Agent tidak ditemukan."})
		return
	}

	cleanedOpts := persona.CleanJobdescs(input.Options)
	if len(cleanedOpts) == 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "options tidak boleh kosong."})
		return
	}

	dec, err := s.Store.CreateDecision(models.Decision{
		AgentSlug: slug,
		Title:     title,
		Summary:   strings.TrimSpace(input.Summary),
		Options:   cleanedOpts,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	// Set agent to need_approval
	ag.Status = "need_approval"
	ag.ThoughtBubble = truncate("Butuh keputusan: "+title, 80)
	updatedAg, _ := s.Store.UpdateAgent(*ag)
	s.Hub.TouchAgentHeartbeat(slug)

	logEntry, _ := s.Store.CreateLog(models.ActivityLog{
		AgentSlug: slug,
		EventType: "decision_requested",
		ToRoom:    &updatedAg.CurrentRoom,
		Status:    updatedAg.Status,
		Progress:  updatedAg.Progress,
		Message:   fmt.Sprintf("%s meminta keputusan: %s", updatedAg.Name, title),
	})

	s.Hub.Emit("agent_updated", map[string]any{"agent": updatedAg})
	s.Hub.Emit("log_added", map[string]any{"log": logEntry})
	s.Hub.Emit("decision_added", map[string]any{"decision": dec})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "decision": dec, "agent": updatedAg})
}

func (s *Server) handleListDecisions(w http.ResponseWriter, r *http.Request) {
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	decisions, err := s.Store.ListDecisions(status, 40)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(decisions), "decisions": decisions})
}

func (s *Server) handleResolveDecision(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimSpace(r.PathValue("id"))
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "ID decision tidak valid."})
		return
	}
	var input struct {
		Option string `json:"option"`
		Note   string `json:"note"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "JSON tidak valid"})
		return
	}
	chosen := strings.TrimSpace(input.Option)
	if chosen == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": "option wajib dipilih."})
		return
	}

	existing, err := s.Store.FindDecisionByID(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if existing == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Decision tidak ditemukan."})
		return
	}

	note := strings.TrimSpace(input.Note)
	dec, err := s.Store.ResolveDecision(id, chosen, note)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	// Resume agent to working + send concise 1-line decision to agent inbox
	if ag, _ := s.Store.FindAgentBySlug(dec.AgentSlug); ag != nil {
		ag.Status = "working"
		ag.ThoughtBubble = truncate("Eksekusi: "+chosen, 80)
		updatedAg, _ := s.Store.UpdateAgent(*ag)
		s.Hub.Emit("agent_updated", map[string]any{"agent": updatedAg})
	}

	msgText := fmt.Sprintf("DECISION #%d (%s): Pilih [%s]", dec.ID, dec.Title, chosen)
	if note != "" {
		msgText += " — Catatan: " + note
	}
	chatMsg, _ := s.Store.CreateChatMessage(models.ChatMessage{
		AgentSlug:   dec.AgentSlug,
		Sender:      "user",
		SenderName:  "Commander",
		Message:     msgText,
		ReplyStatus: "pending",
	})
	s.Hub.Emit("chat_message", map[string]any{"message": chatMsg})
	s.Hub.Emit("decision_resolved", map[string]any{"decision": dec})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "decision": dec, "message": chatMsg})
}
