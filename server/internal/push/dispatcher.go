package push

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/notiflevel"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

const maxBodyRunes = 180

// Store is the data the dispatcher needs; DBStore implements it.
type Store interface {
	ListEnabledDevices(ctx context.Context, userID string) ([]Device, error)
	DisableToken(ctx context.Context, token string) error
	WorkspaceSlug(ctx context.Context, workspaceID string) (string, error)
	// SystemNotificationsMuted reports whether the person muted OS
	// notifications in the workspace, or any of the extra preference groups.
	SystemNotificationsMuted(ctx context.Context, workspaceID, userID string, groups ...string) (bool, error)
	// contango patch 39: notification levels per category.
	NotificationPrefs(ctx context.Context, workspaceID, userID string) (map[string]string, error)
	IssueLabels(ctx context.Context, workspaceID, issueID string) ([]string, error)
	UnreadInboxCount(ctx context.Context, userID string) (int, error)
	ChatSessionTarget(ctx context.Context, sessionID string) (ownerID, agentName string, err error)
	IssueIdentifier(ctx context.Context, issueID string) (string, error)
	ActorName(ctx context.Context, actorType, actorID string) (string, error)
}

type job struct {
	kind        string // "inbox" | "chat"
	userID      string // chat: resolved in process
	workspaceID string
	title       string
	subtitle    string
	body        string
	threadID    string
	sessionID   string
	data        map[string]any
	inbox       inboxInfo
	issueID     string
	actorType   string
	actorID     string
	signalGroup string // smart-inbox signal group, for the notification level
}

// Dispatcher turns inbox:new / chat:done bus events into pushes. Bus
// handlers only enqueue; DB lookups and APNs calls run on workers.
type Dispatcher struct {
	store  Store
	sender Sender
	queue  chan job
}

func NewDispatcher(store Store, sender Sender, queueSize int) *Dispatcher {
	return &Dispatcher{store: store, sender: sender, queue: make(chan job, queueSize)}
}

func (d *Dispatcher) Register(bus *events.Bus) {
	bus.Subscribe(protocol.EventInboxNew, d.onInboxNew)
	bus.Subscribe(protocol.EventChatDone, d.onChatDone)
}

// Start runs workers for the process lifetime.
func (d *Dispatcher) Start(workers int) {
	for i := 0; i < workers; i++ {
		go func() {
			for j := range d.queue {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				d.process(ctx, j)
				cancel()
			}
		}()
	}
}

func (d *Dispatcher) enqueue(j job) {
	select {
	case d.queue <- j:
	default:
		slog.Warn("push queue full; dropping notification", "kind", j.kind)
	}
}

// decode re-marshals a payload fragment so map and struct publishers both work.
func decode(v any, out any) bool {
	raw, err := json.Marshal(v)
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, out) == nil
}

func truncate(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxBodyRunes {
		return string(r)
	}
	return string(r[:maxBodyRunes-1]) + "…"
}

func (d *Dispatcher) onInboxNew(e events.Event) {
	payload, ok := e.Payload.(map[string]any)
	if !ok {
		return
	}
	var item struct {
		ID            string  `json:"id"`
		WorkspaceID   string  `json:"workspace_id"`
		RecipientType string  `json:"recipient_type"`
		RecipientID   string  `json:"recipient_id"`
		Type          string  `json:"type"`
		Title         string  `json:"title"`
		Body          *string `json:"body"`
		IssueID       *string `json:"issue_id"`
		ActorType     *string `json:"actor_type"`
		ActorID       *string `json:"actor_id"`
		Details       struct {
			CommentID string `json:"comment_id"`
			To        string `json:"to"`
			Summary   string `json:"summary"`
			Group     string `json:"group"`
		} `json:"details"`
	}
	if !decode(payload["item"], &item) || item.RecipientType != "member" || item.RecipientID == "" {
		return
	}
	wsID := item.WorkspaceID
	if wsID == "" {
		wsID = e.WorkspaceID
	}
	data := map[string]any{"kind": "inbox", "item_id": item.ID, "type": item.Type}
	thread := item.ID
	if item.IssueID != nil && *item.IssueID != "" {
		data["issue_id"] = *item.IssueID
		thread = *item.IssueID
	}
	if item.Details.CommentID != "" {
		data["comment_id"] = item.Details.CommentID
	}
	body := ""
	if item.Body != nil {
		body = *item.Body
	}
	j := job{kind: "inbox", userID: item.RecipientID, workspaceID: wsID, threadID: thread, data: data,
		inbox: inboxInfo{typ: item.Type, title: item.Title, body: body, to: item.Details.To, summary: item.Details.Summary}}
	if item.IssueID != nil {
		j.issueID = *item.IssueID
	}
	j.signalGroup = item.Details.Group
	if item.ActorType != nil && item.ActorID != nil {
		j.actorType, j.actorID = *item.ActorType, *item.ActorID
	}
	d.enqueue(j)
}

func (d *Dispatcher) onChatDone(e events.Event) {
	var p protocol.ChatDonePayload
	if !decode(e.Payload, &p) {
		return
	}
	first, _, _ := strings.Cut(strings.TrimSpace(p.Content), "\n")
	if first == "" || p.ChatSessionID == "" {
		return
	}
	d.enqueue(job{kind: "chat", workspaceID: e.WorkspaceID, body: truncate(first), threadID: p.ChatSessionID,
		sessionID: p.ChatSessionID, data: map[string]any{"kind": "chat", "session_id": p.ChatSessionID}})
}

func (d *Dispatcher) process(ctx context.Context, j job) {
	if j.kind == "chat" {
		owner, agent, err := d.store.ChatSessionTarget(ctx, j.sessionID)
		if err != nil {
			slog.Warn("push: chat session lookup failed", "session_id", j.sessionID, "error", err)
			return
		}
		if owner == "" {
			return // e.g. a chat driven from an IM channel
		}
		j.userID, j.title = owner, agent
	}
	if j.kind == "inbox" {
		d.resolveInboxText(ctx, &j)
	}
	var groups []string
	if j.kind == "chat" {
		groups = append(groups, "chat_replies") // desktop's chat banner honours it too
	}
	if muted, err := d.store.SystemNotificationsMuted(ctx, j.workspaceID, j.userID, groups...); err != nil || muted {
		return
	}
	devices, err := d.store.ListEnabledDevices(ctx, j.userID)
	if err != nil || len(devices) == 0 {
		return
	}
	slug, err := d.store.WorkspaceSlug(ctx, j.workspaceID)
	if err != nil {
		slog.Warn("push: workspace lookup failed", "workspace_id", j.workspaceID, "error", err)
		return
	}
	j.data["workspace_slug"] = slug
	n := Notification{Title: j.title, Subtitle: j.subtitle, Body: j.body, ThreadID: j.threadID, Data: j.data}
	if count, err := d.store.UnreadInboxCount(ctx, j.userID); err == nil {
		n.Badge = &count
	}
	allowed := d.levelGate(ctx, j)
	for _, dev := range devices {
		if !allowed(notiflevel.SurfaceForPlatform(dev.Platform)) {
			continue
		}
		err := d.sender.Send(ctx, dev, n)
		switch {
		case err == nil:
		case errors.Is(err, ErrTokenInvalid):
			if derr := d.store.DisableToken(ctx, dev.Token); derr != nil {
				slog.Warn("push: disable token failed", "error", derr)
			}
		default:
			slog.Warn("push: send failed", "kind", j.kind, "error", err)
		}
	}
}

// now is the clock for quiet hours (tests replace it).
var now = time.Now

// levelGate answers, per surface, whether this inbox item pushes under the person's notification levels
// (contango patch 39). Chat replies aren't inbox items: they keep pushing as before. A failed lookup pushes, so
// a database hiccup never silences someone.
func (d *Dispatcher) levelGate(ctx context.Context, j job) func(notiflevel.Surface) bool {
	if j.kind != "inbox" {
		return func(notiflevel.Surface) bool { return true }
	}
	prefs, err := d.store.NotificationPrefs(ctx, j.workspaceID, j.userID)
	if err != nil {
		slog.Warn("push: notification preferences lookup failed", "error", err)
		return func(notiflevel.Surface) bool { return true }
	}
	var labels []string
	if j.issueID != "" {
		if labels, err = d.store.IssueLabels(ctx, j.workspaceID, j.issueID); err != nil {
			slog.Warn("push: issue labels lookup failed", "issue_id", j.issueID, "error", err)
		}
	}
	category := notiflevel.CategoryOf(j.inbox.typ, j.signalGroup, labels)
	at := now()
	return func(s notiflevel.Surface) bool {
		return notiflevel.Allowed(prefs, category, s, j.workspaceID, j.userID, at)
	}
}

// resolveInboxText looks up the ticket identifier and actor name. A failed
// lookup only drops that part of the text; the push still goes out.
func (d *Dispatcher) resolveInboxText(ctx context.Context, j *job) {
	if j.issueID != "" {
		if id, err := d.store.IssueIdentifier(ctx, j.issueID); err == nil {
			j.inbox.identifier = id
		} else {
			slog.Warn("push: issue lookup failed", "issue_id", j.issueID, "error", err)
		}
	}
	if j.actorID != "" {
		if name, err := d.store.ActorName(ctx, j.actorType, j.actorID); err == nil {
			j.inbox.actor = name
		} else {
			slog.Warn("push: actor lookup failed", "actor_type", j.actorType, "error", err)
		}
	}
	title, subtitle, body := inboxText(j.inbox)
	j.title, j.subtitle, j.body = title, subtitle, truncate(body)
}
