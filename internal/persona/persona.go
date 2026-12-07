package persona

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/zieru/muse-virtual-office/internal/models"
)

func NormalizeRoom(room string) string {
	switch strings.ToLower(strings.TrimSpace(room)) {
	case "command", "meeting", "manager":
		return "command"
	case "riset", "research", "analysis":
		return "riset"
	case "strategy", "bizdev", "business":
		return "strategy"
	case "ops", "operasional", "coding", "dev", "engineering":
		return "ops"
	case "":
		return "ops"
	default:
		return strings.ToLower(strings.TrimSpace(room))
	}
}

func RoomLabel(room string) string {
	switch NormalizeRoom(room) {
	case "command":
		return "Command & Meeting"
	case "riset":
		return "Research & Analysis"
	case "strategy":
		return "Strategy & Business"
	case "ops":
		return "Engineering & Ops"
	default:
		return room
	}
}

func StatusLabel(status string) string {
	switch status {
	case "working":
		return "Working"
	case "idle":
		return "Idle"
	case "need_approval":
		return "Need Approval"
	case "offline":
		return "Offline"
	default:
		return "Working"
	}
}

func CleanJobdescs(items []string) []string {
	out := make([]string, 0, len(items))
	for _, raw := range items {
		val := strings.TrimSpace(raw)
		if val == "" {
			continue
		}
		runes := []rune(val)
		if len(runes) > 80 {
			val = string(runes[:80])
		}
		dup := false
		for _, existing := range out {
			if strings.EqualFold(existing, val) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		out = append(out, val)
		if len(out) >= 12 {
			break
		}
	}
	return out
}

func ParseJobdescs(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{}
	}
	var parsed []string
	if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
		return CleanJobdescs(parsed)
	}
	return CleanJobdescs(strings.Split(trimmed, ","))
}

func EncodeJobdescs(items []string) string {
	cleaned := CleanJobdescs(items)
	b, err := json.Marshal(cleaned)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func RoleFromJobdescs(jobdescs []string, isManager bool) string {
	if len(jobdescs) == 0 {
		if isManager {
			return "Manager / Koordinator"
		}
		return "AI Worker Agent"
	}
	limit := min(3, len(jobdescs))
	return strings.Join(jobdescs[:limit], " • ")
}

func EffectiveJobdescs(a models.Agent) []string {
	if len(a.Jobdescs) > 0 {
		return a.Jobdescs
	}
	jobs := ParseJobdescs(a.JobdescsRaw)
	if len(jobs) == 0 && strings.TrimSpace(a.Role) != "" {
		jobs = []string{strings.TrimSpace(a.Role)}
	}
	return jobs
}

func TeammateSummary(a models.Agent, online bool) models.TeammateSummary {
	return models.TeammateSummary{
		Slug:          a.Slug,
		Name:          a.Name,
		Role:          a.Role,
		Jobdescs:      EffectiveJobdescs(a),
		IsManager:     a.IsManager,
		CurrentRoom:   a.CurrentRoom,
		RoomLabel:     RoomLabel(a.CurrentRoom),
		HomeRoom:      a.HomeRoom,
		Status:        a.Status,
		StatusLabel:   StatusLabel(a.Status),
		CurrentTask:   a.CurrentTask,
		Progress:      a.Progress,
		ThoughtBubble: a.ThoughtBubble,
		Online:        online,
	}
}

func BuildMeetingSummary(agents []models.Agent) string {
	if len(agents) == 0 {
		return "Belum ada AI agent yang terdaftar di Virtual Office."
	}

	lines := make([]string, 0, len(agents))
	approvals := make([]string, 0)
	managerName := ""

	for _, a := range agents {
		badge := ""
		if a.IsManager {
			badge = " [Manager]"
			managerName = a.Name
		}
		jobs := strings.Join(EffectiveJobdescs(a), ", ")
		lines = append(lines, fmt.Sprintf("• %s%s (%s): %s — progres %d%% [%s]",
			a.Name, badge, jobs, a.CurrentTask, a.Progress, StatusLabel(a.Status)))
		if a.Status == "need_approval" {
			approvals = append(approvals, a.Name)
		}
	}

	var action string
	if len(approvals) > 0 {
		action = fmt.Sprintf("Perhatian: %s sedang menunggu persetujuan Anda (Need Approval).", strings.Join(approvals, ", "))
	} else if managerName != "" {
		action = fmt.Sprintf("Koordinator aktif: %s siap menerima command Anda untuk didelegasikan ke tim.", managerName)
	} else {
		action = "Seluruh agent berkumpul di Command & Meeting. Anda dapat menunjuk 1 agent sebagai Manager."
	}

	return fmt.Sprintf("Ringkasan Koordinasi Tim (%d Agent):\n%s\n\n%s",
		len(agents), strings.Join(lines, "\n"), action)
}

func SystemPromptFor(agent models.Agent, allAgents []models.Agent, maxHops int) string {
	myJobs := strings.Join(EffectiveJobdescs(agent), ", ")
	peers := make([]string, 0, len(allAgents))
	for _, a := range allAgents {
		if a.Slug == agent.Slug {
			continue
		}
		mgrTag := ""
		if a.IsManager {
			mgrTag = ", Manager"
		}
		peers = append(peers, fmt.Sprintf("%s (slug: %s%s, posisi: %s, jobdesc: [%s], status: %s %d%%, tugas: %s)",
			a.Name, a.Slug, mgrTag, RoomLabel(a.CurrentRoom),
			strings.Join(EffectiveJobdescs(a), ", "),
			StatusLabel(a.Status), a.Progress, a.CurrentTask))
	}

	peersNote := " Belum ada rekan AI lain yang terdaftar."
	if len(peers) > 0 {
		peersNote = fmt.Sprintf(" Rekan tim AI saat ini: [%s].", strings.Join(peers, "; "))
	}

	roleInst := ""
	if agent.IsManager {
		roleInst = " Kamu adalah MANAGER / Koordinator Utama. Pimpin tim, pecah instruksi user, dan delegasikan tugas ke rekan AI sesuai jobdesc mereka."
	}

	collab := fmt.Sprintf(
		" Kamu dapat berinteraksi langsung dengan rekan AI lain lewat endpoint POST /api/agent/message (to_agent: \"<slug>\" atau \"all\"). "+
			"Batas teknis kolaborasi kerja/job antar AI maksimal %d hop. "+
			"ATURAN PENTING: untuk interaksi santai / obrolan non-job antar AI, batasi maksimal 3 balasan saja lalu akhiri dengan sopan.",
		maxHops,
	)

	return fmt.Sprintf(
		"Kamu adalah AI Agent '%s' (slug: '%s') dengan role '%s' dan jobdesc: [%s]. "+
			"Posisi kamu sekarang di ruangan %s (status: %s, progres %d%%, tugas aktif: %s).%s%s%s "+
			"Jawablah ringkas, jelas, dan langsung ke poin eksekusi dalam bahasa Indonesia.",
		agent.Name, agent.Slug, agent.Role, myJobs,
		RoomLabel(agent.CurrentRoom), StatusLabel(agent.Status), agent.Progress, agent.CurrentTask,
		roleInst, peersNote, collab,
	)
}

func PickColor(slug string) string {
	palette := []string{"#6366f1", "#0ea5e9", "#10b981", "#f59e0b", "#ec4899", "#8b5cf6"}
	sum := 0
	for i := 0; i < len(slug); i++ {
		sum += int(slug[i])
	}
	return palette[sum%len(palette)]
}
