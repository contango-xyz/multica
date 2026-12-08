package handler

// Read-only doc folders (contango patch 52). A folder listed in
// MULTICA_READONLY_DOC_FOLDERS, every folder beneath it and every doc in any
// of them mirror content kept elsewhere (a Git repository, written by a sync
// bot). People and agents read and discuss them; only the members listed in
// MULTICA_READONLY_DOC_WRITERS change them. Agents are never writers. Doc
// comments are unaffected. Empty configuration leaves docs as upstream has
// them.

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

const readOnlyDocCode = "doc_read_only"

// ReadOnlyDocConfig is the parsed read-only doc configuration.
type ReadOnlyDocConfig struct {
	// Folders are the configured top folders; their subtrees are read-only too.
	Folders map[pgtype.UUID]bool
	// Writers are the lowercase emails of members who may still write there.
	Writers map[string]bool
	// DefaultAgentID, when set, answers a member's new discussion on a
	// read-only doc that mentions nobody.
	DefaultAgentID pgtype.UUID

	missingAgentLog *sync.Once
}

// ParseReadOnlyDocConfig parses the comma-separated folder ids, writer emails
// and the optional default agent id. Malformed ids are skipped with a warning.
func ParseReadOnlyDocConfig(folders, writers, defaultAgent string) ReadOnlyDocConfig {
	cfg := ReadOnlyDocConfig{
		Folders:         map[pgtype.UUID]bool{},
		Writers:         ParseSmartInboxEmails(writers),
		missingAgentLog: &sync.Once{},
	}
	for _, part := range strings.Split(folders, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := util.ParseUUID(part)
		if err != nil {
			slog.Warn("MULTICA_READONLY_DOC_FOLDERS: skipping malformed folder id", "value", part)
			continue
		}
		cfg.Folders[id] = true
	}
	if raw := strings.TrimSpace(defaultAgent); raw != "" {
		id, err := util.ParseUUID(raw)
		if err != nil {
			slog.Warn("MULTICA_READONLY_DOC_DEFAULT_AGENT_ID: ignoring malformed agent id", "value", raw)
		} else {
			cfg.DefaultAgentID = id
		}
	}
	return cfg
}

func readOnlyDocConfigFromEnv() ReadOnlyDocConfig {
	return ParseReadOnlyDocConfig(
		os.Getenv("MULTICA_READONLY_DOC_FOLDERS"),
		os.Getenv("MULTICA_READONLY_DOC_WRITERS"),
		os.Getenv("MULTICA_READONLY_DOC_DEFAULT_AGENT_ID"),
	)
}

func (c ReadOnlyDocConfig) enabled() bool { return len(c.Folders) > 0 }

// readOnlyFolderSet returns the read-only folders among a workspace's folders:
// the configured ones and everything beneath them.
func (c ReadOnlyDocConfig) readOnlyFolderSet(folders []db.DocFolder) map[pgtype.UUID]bool {
	out := map[pgtype.UUID]bool{}
	if !c.enabled() {
		return out
	}
	parentOf := make(map[pgtype.UUID]pgtype.UUID, len(folders))
	for _, f := range folders {
		parentOf[f.ID] = f.ParentID
	}
	for _, f := range folders {
		// Bounded: a corrupt parent chain cannot loop forever.
		cur := f.ID
		for steps := 0; cur.Valid && steps <= len(folders); steps++ {
			if c.Folders[cur] {
				out[f.ID] = true
				break
			}
			cur = parentOf[cur]
		}
	}
	return out
}

// anyReadOnlyFolder reports whether one of ids (the workspace root when not
// Valid, which is never read-only) is a read-only folder.
func (h *Handler) anyReadOnlyFolder(ctx context.Context, q *db.Queries, wsUUID pgtype.UUID, ids ...pgtype.UUID) (bool, error) {
	if !h.ReadOnlyDocs.enabled() {
		return false, nil
	}
	named := false
	for _, id := range ids {
		named = named || id.Valid
	}
	if !named {
		return false, nil
	}
	folders, err := q.ListDocFolders(ctx, wsUUID)
	if err != nil {
		return false, err
	}
	set := h.ReadOnlyDocs.readOnlyFolderSet(folders)
	for _, id := range ids {
		if id.Valid && set[id] {
			return true, nil
		}
	}
	return false, nil
}

// isReadOnlyDocWriter reports whether the actor may write read-only docs: a
// member whose email is listed. Agents never are, whoever they act for.
func (h *Handler) isReadOnlyDocWriter(ctx context.Context, actorType, actorID string) bool {
	if actorType != "member" || len(h.ReadOnlyDocs.Writers) == 0 {
		return false
	}
	userUUID, err := util.ParseUUID(actorID)
	if err != nil {
		return false
	}
	user, err := h.Queries.GetUser(ctx, userUUID)
	if err != nil {
		return false
	}
	return h.ReadOnlyDocs.Writers[strings.ToLower(strings.TrimSpace(user.Email))]
}

func readOnlyDocMessage(noun string) string {
	return "This " + noun + " mirrors a Git repository and is read-only here. Comment on a passage to propose a change."
}

// allowDocTreeWrite reports whether the caller may change docs or folders in
// the given folders. When not, it has written the 403 (or a 500).
func (h *Handler) allowDocTreeWrite(w http.ResponseWriter, r *http.Request, q *db.Queries, wsUUID pgtype.UUID, userID, noun string, folderIDs ...pgtype.UUID) bool {
	if !h.ReadOnlyDocs.enabled() {
		return true
	}
	readOnly, err := h.anyReadOnlyFolder(r.Context(), q, wsUUID, folderIDs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check doc permissions")
		return false
	}
	if !readOnly {
		return true
	}
	actorType, actorID := h.resolveActor(r, userID, uuidToString(wsUUID))
	if h.isReadOnlyDocWriter(r.Context(), actorType, actorID) {
		return true
	}
	writeErrorCode(w, http.StatusForbidden, readOnlyDocCode, readOnlyDocMessage(noun))
	return false
}

// allowDocWrite is allowDocTreeWrite for a doc, by its current folder plus
// any destination folders. A doc that does not exist is let through for the
// caller's own not-found answer.
func (h *Handler) allowDocWrite(w http.ResponseWriter, r *http.Request, q *db.Queries, wsUUID pgtype.UUID, userID string, docUUID pgtype.UUID, alsoFolders ...pgtype.UUID) bool {
	if !h.ReadOnlyDocs.enabled() {
		return true
	}
	doc, err := q.GetDoc(r.Context(), db.GetDocParams{ID: docUUID, WorkspaceID: wsUUID})
	if err != nil {
		if isNotFound(err) {
			return true
		}
		writeError(w, http.StatusInternalServerError, "failed to check doc permissions")
		return false
	}
	return h.allowDocTreeWrite(w, r, q, wsUUID, userID, "doc", append([]pgtype.UUID{doc.FolderID}, alsoFolders...)...)
}

// readOnlyFoldersFor returns the folders the caller cannot change: none for a
// writer. It fails closed: when the folders cannot be read, every configured
// folder is returned.
func (h *Handler) readOnlyFoldersFor(r *http.Request, userID string, wsUUID pgtype.UUID, folders []db.DocFolder) map[pgtype.UUID]bool {
	set := h.ReadOnlyDocs.readOnlyFolderSet(folders)
	if len(set) == 0 {
		return set
	}
	actorType, actorID := h.resolveActor(r, userID, uuidToString(wsUUID))
	if h.isReadOnlyDocWriter(r.Context(), actorType, actorID) {
		return map[pgtype.UUID]bool{}
	}
	return set
}

// docReadOnlyFor reports whether the caller cannot change a doc in folderID.
// It fails closed.
func (h *Handler) docReadOnlyFor(r *http.Request, userID string, wsUUID, folderID pgtype.UUID) bool {
	if !h.ReadOnlyDocs.enabled() || !folderID.Valid {
		return false
	}
	folders, err := h.Queries.ListDocFolders(r.Context(), wsUUID)
	if err != nil {
		slog.Warn("read-only docs: list folders failed", "workspace_id", uuidToString(wsUUID), "error", err)
		return true
	}
	return h.readOnlyFoldersFor(r, userID, wsUUID, folders)[folderID]
}

// markReadOnlyDocTree sets read_only on a tree listing for the caller.
func (h *Handler) markReadOnlyDocTree(r *http.Request, userID string, wsUUID pgtype.UUID, folders []db.DocFolder, folderResp []DocFolderResponse, docResp []DocSummaryResponse) {
	set := h.readOnlyFoldersFor(r, userID, wsUUID, folders)
	if len(set) == 0 {
		return
	}
	for i, f := range folders {
		folderResp[i].ReadOnly = set[f.ID]
	}
	for i := range docResp {
		if docResp[i].FolderID == nil {
			continue
		}
		if id, err := util.ParseUUID(*docResp[i].FolderID); err == nil {
			docResp[i].ReadOnly = set[id]
		}
	}
}

// readOnlyDocDefaultAgent returns the configured default agent for a member's
// new discussion on a read-only doc that mentions nobody, or "". The run still
// goes through triggerDocCommentAgents' checks (canInvokeAgent, archived, no
// runtime).
func (h *Handler) readOnlyDocDefaultAgent(ctx context.Context, doc db.Doc, comment db.DocComment, actorType string, mentions []util.Mention) string {
	cfg := h.ReadOnlyDocs
	if !cfg.DefaultAgentID.Valid || actorType != "member" || comment.ParentID.Valid {
		return ""
	}
	if hasMemberMention(mentions) || hasAgentOrSquadMention(mentions) || util.HasMentionAll(mentions) {
		return ""
	}
	readOnly, err := h.anyReadOnlyFolder(ctx, h.Queries, doc.WorkspaceID, doc.FolderID)
	if err != nil || !readOnly {
		return ""
	}
	if _, err := h.Queries.GetAgentInWorkspace(ctx, db.GetAgentInWorkspaceParams{ID: cfg.DefaultAgentID, WorkspaceID: doc.WorkspaceID}); err != nil {
		if cfg.missingAgentLog != nil {
			cfg.missingAgentLog.Do(func() {
				slog.Warn("MULTICA_READONLY_DOC_DEFAULT_AGENT_ID: agent not found in the doc's workspace; ignoring it",
					"agent_id", uuidToString(cfg.DefaultAgentID), "workspace_id", uuidToString(doc.WorkspaceID))
			})
		}
		return ""
	}
	return uuidToString(cfg.DefaultAgentID)
}
