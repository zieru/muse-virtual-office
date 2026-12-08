package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zieru/muse-virtual-office/internal/auth"
	"github.com/zieru/muse-virtual-office/internal/config"
	"github.com/zieru/muse-virtual-office/internal/db"
	"github.com/zieru/muse-virtual-office/internal/hub"
)

func newTestServer(t *testing.T, webPassword, envFile string) (*Server, string) {
	t.Helper()
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open sqlite memory: %v", err)
	}
	if err := store.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = store.SQL.Close() })

	cfg := config.Config{
		APIKey:       "test-voffice-key",
		WebPassword:  webPassword,
		EnvFile:      envFile,
		GitHubRepo:   "zieru/muse-virtual-office",
		MaxAgentHops: 10,
	}
	htmlBytes, err := os.ReadFile(filepath.Join("..", "..", "public", "virtual-office.html"))
	if err != nil {
		t.Fatalf("read virtual-office.html: %v", err)
	}
	srv := New("v0.5.3", cfg, store, hub.New(), string(htmlBytes))
	tok := ""
	if webPassword != "" {
		tok = auth.DeriveWebToken(webPassword, cfg.APIKey)
	}
	return srv, tok
}

func doReq(t *testing.T, srv *Server, method, path string, body any, headers map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	var parsed map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
	return rec, parsed
}

func TestUIRendersIsometricCanvasWithoutWebGLOrMuse(t *testing.T) {
	srv, _ := newTestServer(t, "test-web-pass", "")
	rec, _ := doReq(t, srv, http.MethodGet, "/", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	html := rec.Body.String()
	for _, must := range []string{"AI VIRTUAL OFFICE", "iso-canvas", "auth-gate", "Live Work Feed", "Edit Jobdesc", "Fullscreen", "btn-hud-revenue", "btn-hud-research", "btn-toggle-inspector", "btn-toggle-logs"} {
		if !strings.Contains(html, must) {
			t.Fatalf("expected HTML to contain %q", must)
		}
	}
	for _, forbidden := range []string{"three.min.js", "WebGLRenderer", "MUSE VIRTUAL OFFICE"} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("expected HTML NOT to contain %q", forbidden)
		}
	}
}

func TestWebAuthMandatorySetupLoginAndEnvPersistence(t *testing.T) {
	tmpEnv := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(tmpEnv, []byte("APP_ENV=testing\nVOFFICE_API_KEY=\"kunci-test\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	srv, _ := newTestServer(t, "", tmpEnv)
	srv.Config.APIKey = "kunci-test"

	rec, body := doReq(t, srv, http.MethodGet, "/api/state", nil, nil)
	if rec.Code != http.StatusUnauthorized || body["setup_required"] != true {
		t.Fatalf("expected 401 setup_required=true, got %d %v", rec.Code, body)
	}

	rec, body = doReq(t, srv, http.MethodGet, "/api/auth/status", nil, nil)
	if rec.Code != http.StatusOK || body["configured"] != false {
		t.Fatalf("expected configured=false, got %d %v", rec.Code, body)
	}

	// Setup password
	rec, body = doReq(t, srv, http.MethodPost, "/api/auth/setup", map[string]any{
		"password":         "rahasiaku2026",
		"confirm_password": "rahasiaku2026",
	}, nil)
	if rec.Code != http.StatusOK || body["persisted_env"] != true {
		t.Fatalf("expected setup OK, got %d %v", rec.Code, body)
	}
	token := body["token"].(string)

	envText, _ := os.ReadFile(tmpEnv)
	if !strings.Contains(string(envText), `VOFFICE_WEB_PASSWORD="rahasiaku2026"`) {
		t.Fatalf("expected plaintext password persisted to .env, got: %s", string(envText))
	}

	// Second setup blocked
	rec, _ = doReq(t, srv, http.MethodPost, "/api/auth/setup", map[string]any{
		"password":         "overwrite",
		"confirm_password": "overwrite",
	}, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on second setup, got %d", rec.Code)
	}

	// Login check
	rec, _ = doReq(t, srv, http.MethodPost, "/api/auth/login", map[string]any{"password": "wrong"}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", rec.Code)
	}
	rec, body = doReq(t, srv, http.MethodPost, "/api/auth/login", map[string]any{"password": "rahasiaku2026"}, nil)
	if rec.Code != http.StatusOK || body["token"] != token {
		t.Fatalf("expected login OK with same token, got %d %v", rec.Code, body)
	}

	// Protected /api/state succeeds with token
	rec, body = doReq(t, srv, http.MethodGet, "/api/state", nil, map[string]string{"X-VOffice-Web-Token": token})
	if rec.Code != http.StatusOK || body["version"] != "v0.5.3" {
		t.Fatalf("expected 200 v0.5.3, got %d %v", rec.Code, body)
	}
}

func TestAgentsCRUDPatchMultiJobdescAndMeeting(t *testing.T) {
	srv, wt := newTestServer(t, "test-web-pass", "")
	wh := map[string]string{"X-VOffice-Web-Token": wt}

	rec, body := doReq(t, srv, http.MethodPost, "/api/agents", map[string]any{
		"slug":       "coder-ai",
		"name":       "Coder AI",
		"jobdescs":   []string{"Backend Go", "SQLite"},
		"room":       "operasional",
		"is_manager": false,
	}, wh)
	if rec.Code != http.StatusOK {
		t.Fatalf("create agent failed: %d %v", rec.Code, body)
	}
	ag := body["agent"].(map[string]any)
	if ag["current_room"] != "ops" || len(ag["jobdescs"].([]any)) != 2 {
		t.Fatalf("unexpected agent: %v", ag)
	}

	rec, body = doReq(t, srv, http.MethodPatch, "/api/agents/coder-ai", map[string]any{
		"name":       "Coder AI Pro",
		"jobdescs":   []string{"Backend Go", "Alpine Deploy", "Security"},
		"room":       "riset",
		"is_manager": true,
	}, wh)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch failed: %d %v", rec.Code, body)
	}
	ag = body["agent"].(map[string]any)
	if ag["is_manager"] != true || ag["current_room"] != "riset" || len(ag["jobdescs"].([]any)) != 3 {
		t.Fatalf("unexpected patched agent: %v", ag)
	}

	// Meeting toggle
	rec, body = doReq(t, srv, http.MethodPost, "/api/meeting", map[string]any{"active": true}, wh)
	if rec.Code != http.StatusOK || body["meeting_active"] != true {
		t.Fatalf("meeting true failed: %d %v", rec.Code, body)
	}
	rec, body = doReq(t, srv, http.MethodPost, "/api/meeting", map[string]any{"active": false}, wh)
	if rec.Code != http.StatusOK || body["meeting_active"] != false {
		t.Fatalf("meeting false failed: %d %v", rec.Code, body)
	}
}

func TestInterAgentRosterMessagingAutoForwardAndMaxHops10(t *testing.T) {
	srv, _ := newTestServer(t, "test-web-pass", "")
	ah := map[string]string{"Authorization": "Bearer test-voffice-key"}

	doReq(t, srv, http.MethodPost, "/api/agent/event", map[string]any{
		"agent":      "kazman",
		"name":       "Kazman",
		"jobdescs":   []string{"Riset & Strategi", "Koordinator Tim"},
		"is_manager": true,
		"room":       "command",
		"status":     "working",
		"progress":   55,
	}, ah)

	doReq(t, srv, http.MethodPost, "/api/agent/event", map[string]any{
		"agent":      "sangkan",
		"name":       "Sangkan",
		"jobdescs":   []string{"Backend Go", "Deploy Alpine"},
		"is_manager": false,
		"room":       "ops",
		"status":     "working",
		"progress":   80,
	}, ah)

	// Roster
	rec, body := doReq(t, srv, http.MethodGet, "/api/agent/roster", nil, ah)
	if rec.Code != http.StatusOK || len(body["agents"].([]any)) != 2 {
		t.Fatalf("expected 2 agents in roster, got %d %v", rec.Code, body)
	}

	// Kazman -> Sangkan
	rec, body = doReq(t, srv, http.MethodPost, "/api/agent/message", map[string]any{
		"from_agent": "kazman",
		"to_agent":   "sangkan",
		"kind":       "delegate",
		"message":    "Tolong cek kesiapan deploy Alpine.",
	}, ah)
	if rec.Code != http.StatusOK || body["hop_count"] != float64(1) {
		t.Fatalf("peer message failed: %d %v", rec.Code, body)
	}

	// Sangkan polls inbox
	rec, body = doReq(t, srv, http.MethodGet, "/api/agent/inbox?agent=sangkan", nil, ah)
	if rec.Code != http.StatusOK {
		t.Fatalf("inbox failed: %d", rec.Code)
	}
	pending := body["pending"].([]any)
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending item, got %d", len(pending))
	}
	item := pending[0].(map[string]any)
	prompt := item["system_prompt"].(string)
	if !strings.Contains(prompt, "Riset & Strategi") || !strings.Contains(prompt, "Engineering & Ops") || !strings.Contains(prompt, "maks 3 balasan") {
		t.Fatalf("prompt missing expected team/non-job instructions: %s", prompt)
	}
	msgID := int64(item["message_id"].(float64))

	// Sangkan replies -> auto-forwarded to Kazman as hop 2
	rec, _ = doReq(t, srv, http.MethodPost, "/api/agent/reply", map[string]any{
		"agent":       "sangkan",
		"in_reply_to": msgID,
		"message":     "Deploy Alpine siap.",
	}, ah)
	if rec.Code != http.StatusOK {
		t.Fatalf("reply failed: %d", rec.Code)
	}

	rec, body = doReq(t, srv, http.MethodGet, "/api/agent/inbox?agent=kazman", nil, ah)
	kPending := body["pending"].([]any)
	if len(kPending) != 1 || kPending[0].(map[string]any)["hop_count"] != float64(2) {
		t.Fatalf("expected hop 2 forwarded to kazman, got %v", body)
	}
	lastID := int64(kPending[0].(map[string]any)["message_id"].(float64))

	// Walk up to hop 10, hop 11 returns 429
	for hop := 3; hop <= 10; hop++ {
		sender, receiver := "kazman", "sangkan"
		if hop%2 == 0 {
			sender, receiver = "sangkan", "kazman"
		}
		rec, body = doReq(t, srv, http.MethodPost, "/api/agent/message", map[string]any{
			"from_agent":  sender,
			"to_agent":    receiver,
			"kind":        "ask",
			"in_reply_to": lastID,
			"message":     fmt.Sprintf("Follow-up hop %d", hop),
		}, ah)
		if rec.Code != http.StatusOK {
			t.Fatalf("hop %d failed: %d %v", hop, rec.Code, body)
		}
		msgs := body["messages"].([]any)
		lastID = int64(msgs[0].(map[string]any)["id"].(float64))
	}

	rec, _ = doReq(t, srv, http.MethodPost, "/api/agent/message", map[string]any{
		"from_agent":  "kazman",
		"to_agent":    "sangkan",
		"kind":        "chat",
		"in_reply_to": lastID,
		"message":     "Hop 11 blocked",
	}, ah)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on hop 11, got %d", rec.Code)
	}
}

func TestRevenueAccumulationAndHistory(t *testing.T) {
	srv, wt := newTestServer(t, "test-web-pass", "")
	ah := map[string]string{"Authorization": "Bearer test-voffice-key"}
	wh := map[string]string{"X-VOffice-Web-Token": wt}

	doReq(t, srv, http.MethodPost, "/api/agent/event", map[string]any{
		"agent":          "kazman",
		"name":           "Kazman",
		"room":           "strategy",
		"status":         "working",
		"revenue_amount": 250.5,
		"revenue_status": "potential",
		"revenue_title":  "Solana Security Bounty",
	}, ah)

	// Record earned revenue via /api/agent/revenue (deducts from potential -> earned)
	rec, body := doReq(t, srv, http.MethodPost, "/api/agent/revenue", map[string]any{
		"agent":      "kazman",
		"title":      "Go Auth Bug Fix",
		"amount_usd": 120.25,
		"status":     "earned",
		"notes":      "github-bounty",
	}, ah)
	if rec.Code != http.StatusOK {
		t.Fatalf("record earned revenue failed: %d %v", rec.Code, body)
	}
	ag := body["agent"].(map[string]any)
	if ag["total_earned_usd"] != 120.25 || ag["potential_usd"] != 130.25 {
		t.Fatalf("unexpected accumulated agent USD: earned=%v potential=%v", ag["total_earned_usd"], ag["potential_usd"])
	}

	// Second earned revenue accumulates
	rec, body = doReq(t, srv, http.MethodPost, "/api/agents/kazman/revenue", map[string]any{
		"title":      "CLI Audit",
		"amount_usd": 79.75,
		"status":     "earned",
	}, wh)
	if rec.Code != http.StatusOK {
		t.Fatalf("web add revenue failed: %d %v", rec.Code, body)
	}
	if body["total_earned_usd"] != 200.0 || body["potential_usd"] != 50.5 {
		t.Fatalf("unexpected totals: earned=%v potential=%v", body["total_earned_usd"], body["potential_usd"])
	}

	// History contains all 3 events
	rec, body = doReq(t, srv, http.MethodGet, "/api/revenue?agent=kazman", nil, wh)
	if rec.Code != http.StatusOK || len(body["events"].([]any)) != 3 {
		t.Fatalf("expected 3 revenue events, got %d %v", rec.Code, body)
	}
}

func TestResearchNotesArchiveAndSearch(t *testing.T) {
	srv, wt := newTestServer(t, "test-web-pass", "")
	ah := map[string]string{"Authorization": "Bearer test-voffice-key"}
	wh := map[string]string{"X-VOffice-Web-Token": wt}

	doReq(t, srv, http.MethodPost, "/api/agent/event", map[string]any{
		"agent": "kazman", "name": "Kazman", "room": "riset", "status": "working",
	}, ah)

	rec, body := doReq(t, srv, http.MethodPost, "/api/agent/research", map[string]any{
		"agent":      "kazman",
		"title":      "Benchmark SQLite Pure Go",
		"summary":    "modernc.org/sqlite zero-CGO builds in 35s on Alpine musl.",
		"tags":       "go,sqlite,alpine",
		"source_url": "https://example.com/sqlite",
	}, ah)
	if rec.Code != http.StatusOK {
		t.Fatalf("create research failed: %d %v", rec.Code, body)
	}

	_, _ = doReq(t, srv, http.MethodPost, "/api/research", map[string]any{
		"agent":   "kazman",
		"title":   "Solana RPC Latency",
		"summary": "Tokyo node < 40ms.",
		"tags":    "solana,rpc",
	}, wh)

	rec, body = doReq(t, srv, http.MethodGet, "/api/agent/research?q=alpine", nil, ah)
	if rec.Code != http.StatusOK {
		t.Fatalf("search research failed: %d %v", rec.Code, body)
	}
	notes := body["notes"].([]any)
	if len(notes) != 1 || notes[0].(map[string]any)["title"] != "Benchmark SQLite Pure Go" {
		t.Fatalf("unexpected search results: %v", notes)
	}
}

func TestTokenSavingCompactInboxAndNoReply(t *testing.T) {
	srv, _ := newTestServer(t, "test-web-pass", "")
	ah := map[string]string{"Authorization": "Bearer test-voffice-key"}

	doReq(t, srv, http.MethodPost, "/api/agent/event", map[string]any{
		"agent": "kazman", "name": "Kazman", "room": "command", "status": "working", "is_manager": true,
	}, ah)
	doReq(t, srv, http.MethodPost, "/api/agent/event", map[string]any{
		"agent": "sangkan", "name": "Sangkan", "room": "ops", "status": "working",
	}, ah)

	// One-way message with no_reply=true -> never enters pending LLM inbox
	rec, body := doReq(t, srv, http.MethodPost, "/api/agent/message", map[string]any{
		"from_agent": "sangkan",
		"to_agent":   "kazman",
		"kind":       "report",
		"no_reply":   true,
		"message":    "DONE: Build verified.",
	}, ah)
	if rec.Code != http.StatusOK || body["ok"] != true {
		t.Fatalf("no_reply message failed: %d %v", rec.Code, body)
	}
	rec, body = doReq(t, srv, http.MethodGet, "/api/agent/inbox?agent=kazman", nil, ah)
	if rec.Code != http.StatusOK || len(body["pending"].([]any)) != 0 {
		t.Fatalf("expected 0 pending for no_reply message, got %v", body)
	}

	// Normal ask message returns compact fields in inbox
	_, _ = doReq(t, srv, http.MethodPost, "/api/agent/message", map[string]any{
		"from_agent": "sangkan",
		"to_agent":   "kazman",
		"kind":       "ask",
		"message":    "Apakah deploy siap?",
	}, ah)
	rec, body = doReq(t, srv, http.MethodGet, "/api/agent/inbox?agent=kazman", nil, ah)
	if rec.Code != http.StatusOK {
		t.Fatalf("inbox failed: %d", rec.Code)
	}
	pending := body["pending"].([]any)
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending item, got %d", len(pending))
	}
	item := pending[0].(map[string]any)
	if _, ok := item["teammates_compact"]; !ok {
		t.Fatalf("expected teammates_compact on inbox item")
	}
	if _, ok := item["recent_office_compact"]; !ok {
		t.Fatalf("expected recent_office_compact on inbox item")
	}
}

func TestSystemLogsIsolatedFromManagerInbox(t *testing.T) {
	srv, wt := newTestServer(t, "test-web-pass", "")
	ah := map[string]string{"Authorization": "Bearer test-voffice-key"}
	wh := map[string]string{"X-VOffice-Web-Token": wt}

	doReq(t, srv, http.MethodPost, "/api/agent/event", map[string]any{
		"agent": "kazman", "name": "Kazman", "room": "command", "status": "working", "is_manager": true,
	}, ah)
	doReq(t, srv, http.MethodPost, "/api/agent/event", map[string]any{
		"agent": "sangkan", "name": "Sangkan", "room": "ops", "status": "working",
	}, ah)

	// Direct system log
	rec, body := doReq(t, srv, http.MethodPost, "/api/agent/system-log", map[string]any{
		"source":  "supervisor",
		"level":   "warn",
		"message": "Restart bridge ke-8 selesai.",
	}, ah)
	if rec.Code != http.StatusOK || body["ok"] != true {
		t.Fatalf("system-log failed: %d %v", rec.Code, body)
	}

	// Auto-filtered peer message about supervisor/bridge restart -> routed to system_logs, NOT Manager inbox
	rec, body = doReq(t, srv, http.MethodPost, "/api/agent/message", map[string]any{
		"from_agent": "sangkan",
		"to_agent":   "kazman",
		"kind":       "report",
		"message":    "Bridge Virtual Office sempat mati lagi (kemungkinan VM diganti) dan sudah dinyalakan lagi lewat supervisor.",
	}, ah)
	if rec.Code != http.StatusOK || body["routed_to_syslog"] != true {
		t.Fatalf("expected auto-filter to syslog, got %d %v", rec.Code, body)
	}

	// Manager inbox MUST remain empty (0 LLM tokens wasted)
	rec, body = doReq(t, srv, http.MethodGet, "/api/agent/inbox?agent=kazman", nil, ah)
	if rec.Code != http.StatusOK || len(body["pending"].([]any)) != 0 {
		t.Fatalf("expected Manager inbox empty for system logs, got %v", body)
	}

	// On-demand read returns both system logs
	rec, body = doReq(t, srv, http.MethodGet, "/api/system-logs", nil, wh)
	if rec.Code != http.StatusOK || len(body["system_logs"].([]any)) != 2 {
		t.Fatalf("expected 2 system logs, got %d %v", rec.Code, body)
	}
}

func TestDecisionCreateAndResolveFlow(t *testing.T) {
	srv, wt := newTestServer(t, "test-web-pass", "")
	ah := map[string]string{"Authorization": "Bearer test-voffice-key"}
	wh := map[string]string{"X-VOffice-Web-Token": wt}

	doReq(t, srv, http.MethodPost, "/api/agent/event", map[string]any{
		"agent": "kazman", "name": "Kazman", "room": "strategy", "status": "working",
	}, ah)

	// Agent creates decision card
	rec, body := doReq(t, srv, http.MethodPost, "/api/agent/decision", map[string]any{
		"agent":   "kazman",
		"title":   "Pilih Strategi Bounty",
		"summary": "Ada 2 target bounty aktif minggu ini.",
		"options": []string{"Opsi A: Audit Go", "Opsi B: Solana Bot"},
	}, ah)
	if rec.Code != http.StatusOK {
		t.Fatalf("create decision failed: %d %v", rec.Code, body)
	}
	dec := body["decision"].(map[string]any)
	decID := int64(dec["id"].(float64))
	if body["agent"].(map[string]any)["status"] != "need_approval" {
		t.Fatalf("expected agent status need_approval")
	}

	// Commander resolves via UI endpoint
	rec, body = doReq(t, srv, http.MethodPost, fmt.Sprintf("/api/decisions/%d/resolve", decID), map[string]any{
		"option": "Opsi A: Audit Go",
		"note":   "Fokus speed",
	}, wh)
	if rec.Code != http.StatusOK || body["decision"].(map[string]any)["status"] != "resolved" {
		t.Fatalf("resolve decision failed: %d %v", rec.Code, body)
	}

	// Agent receives concise 1-line decision in inbox
	rec, body = doReq(t, srv, http.MethodGet, "/api/agent/inbox?agent=kazman", nil, ah)
	pending := body["pending"].([]any)
	if len(pending) != 1 || !strings.Contains(pending[0].(map[string]any)["user_message"].(string), "Opsi A: Audit Go") {
		t.Fatalf("expected resolved decision in agent inbox, got %v", body)
	}
}

func TestMicroUSDFormatting(t *testing.T) {
	if got := formatUSD(0.00035); got != "$0.00035" {
		t.Fatalf("expected $0.00035, got %s", got)
	}
	if got := formatUSD(12.5); got != "$12.50" {
		t.Fatalf("expected $12.50, got %s", got)
	}
}
