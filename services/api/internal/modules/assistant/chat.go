package assistant

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

// ---- retrieval ----

type scored struct {
	ID    string
	Score float64
}

// retrieve finds the chunks most relevant to query among the student's selected documents (all of
// them when docIDs is empty) by fusing keyword and, when configured, vector ranking.
func (h *Handler) retrieve(ctx context.Context, uid string, docIDs []string, query string, limit int) ([]scored, error) {
	kw, err := h.store.KeywordSearch(ctx, uid, docIDs, query, candidatePool)
	if err != nil {
		return nil, err
	}
	lists := [][]string{kw}
	if h.emb != nil {
		ectx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		vecs, err := h.emb.Embed(ectx, []string{query})
		if err != nil {
			// Degrade to keyword-only for this request rather than fail the question.
			h.log.Warn("query embedding failed", "err", err.Error())
		} else {
			vs, err := h.store.VectorSearch(ctx, uid, docIDs, h.emb.Model(), vecs[0], h.minSim, candidatePool)
			if err != nil {
				return nil, err
			}
			lists = append(lists, vs)
		}
	}
	hits := Fuse(limit, lists...)
	out := make([]scored, len(hits))
	for i, hit := range hits {
		out[i] = scored{hit.ChunkID, hit.Score}
	}
	return out, nil
}

// spread picks n chunks evenly across the selected material, in reading order, so a quiz or summary
// covers the start, middle and end rather than only the first pages.
func spread(ids []string, n int) []string {
	if len(ids) <= n {
		return ids
	}
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, ids[i*len(ids)/n])
	}
	return out
}

type searchIn struct {
	Query       string   `json:"query"`
	DocumentIDs []string `json:"document_ids"`
}

func (h *Handler) docSelection(w http.ResponseWriter, r *http.Request, uid string, ids []string) ([]string, bool) {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		if !catalog.IsUUID(id) {
			httpx.WriteError(w, httpx.Validation(map[string]string{"document_ids": "choose your own documents"}))
			return nil, false
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if len(out) > maxSelectedDocs {
		httpx.WriteError(w, httpx.Validation(map[string]string{"document_ids": "select at most 10 documents"}))
		return nil, false
	}
	if len(out) > 0 {
		n, err := h.store.OwnedDocuments(r.Context(), uid, out)
		if err != nil {
			h.fail(w, r, err)
			return nil, false
		}
		if n != len(out) { // some id is not this student's: indistinguishable from "does not exist"
			httpx.WriteError(w, httpx.Validation(map[string]string{"document_ids": "choose your own documents"}))
			return nil, false
		}
	}
	return out, true
}

// search is retrieval only: it works with no AI provider configured and shows exactly which excerpts
// the assistant would be given.
func (h *Handler) search(w http.ResponseWriter, r *http.Request, uid string) {
	var in searchIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := strings.TrimSpace(in.Query)
	if q == "" || utf8.RuneCountInString(q) > MaxQuestion {
		httpx.WriteError(w, httpx.Validation(map[string]string{"query": "enter a search of up to 4000 characters"}))
		return
	}
	if !h.searchLim.allow(uid) {
		httpx.WriteError(w, tooMany())
		return
	}
	if h.emb != nil {
		if err := h.needConsent(r.Context(), uid); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	docs, ok := h.docSelection(w, r, uid, in.DocumentIDs)
	if !ok {
		return
	}
	hits, err := h.retrieve(r.Context(), uid, docs, q, 10)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items, err := h.sourceViews(r.Context(), uid, hits)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) sourceViews(ctx context.Context, uid string, hits []scored) ([]SourceView, error) {
	ids := make([]string, len(hits))
	for i, s := range hits {
		ids[i] = s.ID
	}
	cv, err := h.store.Chunks(ctx, uid, ids)
	if err != nil {
		return nil, err
	}
	out := []SourceView{}
	for _, s := range hits {
		if c, ok := cv[s.ID]; ok { // a chunk deleted between search and fetch is simply skipped
			out = append(out, SourceView{Ref: len(out) + 1, Score: s.Score, Chunk: c})
		}
	}
	return out, nil
}

// ---- conversations ----

func (h *Handler) listConversations(w http.ResponseWriter, r *http.Request, uid string) {
	cs, err := h.store.ListConversations(r.Context(), uid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": cs})
}

type titleIn struct {
	Title string `json:"title"`
}

func validTitle(s string) (string, bool) {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	n := utf8.RuneCountInString(s)
	return s, n >= 1 && n <= 120
}

func (h *Handler) createConversation(w http.ResponseWriter, r *http.Request, uid string) {
	var in titleIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	title := defaultTitle
	if strings.TrimSpace(in.Title) != "" {
		t, ok := validTitle(in.Title)
		if !ok {
			httpx.WriteError(w, httpx.Validation(map[string]string{"title": "use 1 to 120 characters"}))
			return
		}
		title = t
	}
	c, err := h.store.CreateConversation(r.Context(), uid, title)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
}

func (h *Handler) getConversation(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	c, err := h.store.GetConversation(r.Context(), uid, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ms, err := h.store.Messages(r.Context(), uid, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ids := make([]string, 0, len(ms))
	for _, m := range ms {
		if m.Role == "assistant" {
			ids = append(ids, m.ID)
		}
	}
	acts, err := h.store.ActionsForMessages(r.Context(), uid, ids)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	for i := range ms {
		ms[i].Actions = acts[ms[i].ID]
		if ms[i].Actions == nil {
			ms[i].Actions = []ActionView{}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversation": c, "messages": ms})
}

func (h *Handler) renameConversation(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in titleIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	t, valid := validTitle(in.Title)
	if !valid {
		httpx.WriteError(w, httpx.Validation(map[string]string{"title": "use 1 to 120 characters"}))
		return
	}
	if err := h.store.RenameConversation(r.Context(), uid, id, t); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteConversation(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteConversation(r.Context(), uid, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- asking ----

type askIn struct {
	Content      string   `json:"content"`
	Mode         Mode     `json:"mode"`
	Level        string   `json:"level"`
	DocumentIDs  []string `json:"document_ids"`
	AllowGeneral bool     `json:"allow_general"` // permit labelled answers from the model's own knowledge
	AllowActions bool     `json:"allow_actions"` // the client can show confirmation cards, so the model may propose actions
}

type askOut struct {
	UserMessage      MessageView `json:"user_message"`
	AssistantMessage MessageView `json:"assistant_message"`
	DroppedCitations int         `json:"dropped_citations"` // [n] markers the model used that matched no source; removed
}

const insufficientText = "I could not find anything relevant to this in the selected documents, so I won't guess. " +
	"Try selecting different documents, rephrasing with words that appear in your notes, or allow general knowledge " +
	"(it will be clearly labelled as not coming from your documents)."

// askPlan is a validated question with its evidence and prompt, ready to send to the model. The question
// is already stored (so it counts towards the daily limit); undo removes it if no answer is produced.
type askPlan struct {
	cid          string
	conv         Conversation
	in           askIn
	user         MessageView
	srcViews     []SourceView
	sys          string
	msgs         []Msg
	maxTokens    int
	undo         func()
	insufficient bool // no evidence and general knowledge not allowed: answered without calling the model

	// Actions: tools is set only when the generator can propose them and the server can run them.
	tools    []Tool
	refs     []SubjectRef
	subjects map[string]string // the student's subject ids to names; the only ones a proposal may use
	toolOnly bool              // no evidence for a Q&A answer: the model may still be asked for an action, and its text is discarded
	fromDocs bool
	now      time.Time
}

// answer is everything produced for one reply.
type answer struct {
	msg     NewMessage
	cited   []CitedSource
	shown   []SourceView
	dropped int
	actions []NewAction
}

// prepareAsk validates the request and gathers everything up to the model call. On failure it has already
// written the error response and returns false.
func (h *Handler) prepareAsk(w http.ResponseWriter, r *http.Request, uid string) (*askPlan, bool) {
	cid, ok := pathID(w, r)
	if !ok {
		return nil, false
	}
	var in askIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return nil, false
	}
	in.Content = strings.TrimSpace(strings.ToValidUTF8(in.Content, ""))
	if in.Mode == "" {
		in.Mode = ModeAsk
	}
	fields := map[string]string{}
	if n := utf8.RuneCountInString(in.Content); n < 1 || n > MaxQuestion {
		fields["content"] = "write between 1 and 4000 characters"
	}
	if !validModes[in.Mode] {
		fields["mode"] = "choose ask, explain, hint, quiz or summarise"
	}
	if in.Level != "" && !validLevels[in.Level] {
		fields["level"] = "choose beginner, intermediate or advanced"
	}
	if len(fields) > 0 {
		httpx.WriteError(w, httpx.Validation(fields))
		return nil, false
	}
	if h.gen == nil {
		httpx.WriteError(w, &httpx.Error{Status: 503, Code: "ai_unavailable", Message: "the AI assistant is not configured on this server; you can still search your documents"})
		return nil, false
	}
	if !h.askLim.allow(uid) {
		httpx.WriteError(w, tooMany())
		return nil, false
	}
	ctx := r.Context()
	if err := h.needConsent(ctx, uid); err != nil {
		h.fail(w, r, err)
		return nil, false
	}
	conv, err := h.store.GetConversation(ctx, uid, cid)
	if err != nil {
		h.fail(w, r, err)
		return nil, false
	}
	used, err := h.store.CountUserMessagesSince(ctx, uid, h.now().Add(-24*time.Hour))
	if err != nil {
		h.fail(w, r, err)
		return nil, false
	}
	if used >= h.daily {
		httpx.WriteError(w, &httpx.Error{Status: 429, Code: "daily_limit", Message: "you have reached today's question limit; it resets on a rolling 24-hour basis"})
		return nil, false
	}
	docs, ok := h.docSelection(w, r, uid, in.DocumentIDs)
	if !ok {
		return nil, false
	}

	history, err := h.store.RecentTurns(ctx, uid, cid, historyTurns)
	if err != nil {
		h.fail(w, r, err)
		return nil, false
	}
	// The question is stored first so it counts towards the daily limit; it is removed again if the
	// provider fails, so a failed call does not use up the student's quota.
	userID, err := h.store.AddMessage(ctx, uid, NewMessage{ConversationID: cid, Role: "user", Content: in.Content, Mode: in.Mode}, nil)
	if err != nil {
		h.fail(w, r, err)
		return nil, false
	}
	undo := func() { _ = h.store.DeleteMessage(context.WithoutCancel(ctx), uid, userID) }

	reading := in.Mode == ModeQuiz || in.Mode == ModeSummarise
	var picked []scored
	if reading {
		ids, err := h.store.OrderedChunkIDs(ctx, uid, docs, 2000)
		if err != nil {
			undo()
			h.fail(w, r, err)
			return nil, false
		}
		for _, id := range spread(ids, readChunks) {
			picked = append(picked, scored{ID: id})
		}
		if len(picked) == 0 {
			undo()
			httpx.WriteError(w, httpx.Validation(map[string]string{"document_ids": "upload or select a document first"}))
			return nil, false
		}
	} else {
		picked, err = h.retrieve(ctx, uid, docs, in.Content, contextChunks)
		if err != nil {
			undo()
			h.fail(w, r, err)
			return nil, false
		}
	}
	srcViews, err := h.sourceViews(ctx, uid, picked)
	if err != nil {
		undo()
		h.fail(w, r, err)
		return nil, false
	}

	userView := MessageView{ID: userID, Role: "user", Content: in.Content, Mode: string(in.Mode), Sources: []SourceView{}, Actions: []ActionView{}, CreatedAt: h.now()}

	plan := &askPlan{cid: cid, conv: conv, in: in, user: userView, srcViews: srcViews, undo: undo, now: h.now(), fromDocs: len(srcViews) > 0}
	if tc, ok := h.gen.(ToolCapable); ok && tc.SupportsTools() && h.actionsOn() && in.AllowActions {
		refs, err := h.store.ListSubjectRefs(ctx, uid)
		if err != nil {
			undo()
			h.fail(w, r, err)
			return nil, false
		}
		recent, err := h.store.CountActionsSince(ctx, uid, h.now().Add(-24*time.Hour))
		if err != nil {
			undo()
			h.fail(w, r, err)
			return nil, false
		}
		if recent < actionsPerDay {
			plan.tools = actionTools()
			plan.refs = refs
			plan.subjects = make(map[string]string, len(refs))
			for _, s := range refs {
				plan.subjects[s.ID] = s.Name
			}
		}
	}
	// No evidence and general knowledge not allowed: answer deterministically, without calling the model,
	// unless actions are on, in which case the model is asked only whether the student wants an action.
	if len(srcViews) == 0 && !in.AllowGeneral {
		if plan.tools == nil {
			plan.insufficient = true
			return plan, true
		}
		plan.toolOnly = true
		plan.sys = actionOnlySystem + "\n\n" + actionsPrompt(plan.refs, plan.now)
		plan.msgs = []Msg{{Role: "user", Content: in.Content}}
		plan.maxTokens = 600
		return plan, true
	}
	srcs := make([]Source, len(srcViews))
	for i, v := range srcViews {
		srcs[i] = Source{Ref: v.Ref, Title: v.Chunk.DocumentTitle, Page: v.Chunk.Page, Text: v.Chunk.Content}
	}
	plan.sys, plan.msgs = BuildPrompt(in.Mode, in.Level, in.Content, srcs, in.AllowGeneral, cleanHistory(history))
	if plan.tools != nil {
		plan.sys += "\n\n" + actionsPrompt(plan.refs, plan.now)
	}
	plan.maxTokens = 1200
	if in.Mode == ModeQuiz {
		plan.maxTokens = 1800
	}
	return plan, true
}

// finish turns the model's output into the reply: citations are checked against the sources that were
// actually supplied (markers that match none are removed) and action proposals are validated.
func (p *askPlan) finish(res GenResult) answer {
	// Tool calls are honoured only when tools were offered for this request (opt-in, capped, dispatcher set).
	var actions []NewAction
	if p.tools != nil {
		actions = buildActions(res.ToolCalls, p.subjects, p.now, p.fromDocs)
	}
	if p.toolOnly {
		// The model's text is discarded: this call exists only to detect an action request, and a Q&A answer
		// without evidence must stay the fixed "I could not find anything" reply.
		if len(actions) == 0 {
			return answer{msg: p.insufficientMessage(), shown: p.srcViews}
		}
		return answer{msg: NewMessage{ConversationID: p.cid, Role: "assistant", Content: actionOnlyText(len(actions)), Mode: p.in.Mode, Basis: "action", Model: res.Model, InputTokens: res.InputTokens, OutputTokens: res.OutputTokens}, actions: actions}
	}
	text, refs, dropped := ParseCitations(res.Text, len(p.srcViews))
	basis := "insufficient"
	switch {
	case len(refs) > 0:
		basis = "grounded"
	case p.in.AllowGeneral:
		basis = "general"
	}
	if strings.TrimSpace(text) == "" {
		if len(actions) > 0 {
			text, basis = actionOnlyText(len(actions)), "action"
		} else {
			text, basis = "I could not turn that into something I can do. Tell me the subject and the date, and I will try again.", "general"
		}
	}
	var ans answer
	for _, ref := range refs {
		v := p.srcViews[ref-1]
		ans.cited = append(ans.cited, CitedSource{Ref: ref, ChunkID: v.Chunk.ID, Score: v.Score})
		ans.shown = append(ans.shown, v)
	}
	ans.msg = NewMessage{ConversationID: p.cid, Role: "assistant", Content: text, Mode: p.in.Mode, Basis: basis, Model: res.Model, InputTokens: res.InputTokens, OutputTokens: res.OutputTokens}
	ans.dropped, ans.actions = dropped, actions
	return ans
}

func (p *askPlan) insufficientMessage() NewMessage {
	return NewMessage{ConversationID: p.cid, Role: "assistant", Content: insufficientText, Mode: p.in.Mode, Basis: "insufficient"}
}

func (h *Handler) ask(w http.ResponseWriter, r *http.Request, uid string) {
	plan, ok := h.prepareAsk(w, r, uid)
	if !ok {
		return
	}
	if plan.insufficient {
		h.respond(w, r, uid, plan, answer{msg: plan.insufficientMessage(), shown: plan.srcViews})
		return
	}
	gctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	res, err := h.gen.Generate(gctx, GenRequest{System: plan.sys, Messages: plan.msgs, MaxTokens: plan.maxTokens, Tools: plan.tools})
	if err != nil {
		plan.undo()
		h.fail(w, r, err)
		return
	}
	h.respond(w, r, uid, plan, plan.finish(res))
}

// persist stores the assistant message and names the conversation after the first question.
func (h *Handler) persist(r *http.Request, uid string, plan *askPlan, ans answer) (MessageView, error) {
	msg, cited, shown := ans.msg, ans.cited, ans.shown
	ctx := context.WithoutCancel(r.Context()) // the answer was paid for: save it even if the client went away
	id, err := h.store.AddMessage(ctx, uid, msg, cited)
	if err != nil {
		return MessageView{}, err
	}
	if plan.conv.Title == defaultTitle {
		t := plan.in.Content
		if utf8.RuneCountInString(t) > 60 {
			rs := []rune(t)
			t = string(rs[:60]) + "…"
		}
		if t, ok := validTitle(t); ok {
			_ = h.store.RenameConversation(ctx, uid, plan.conv.ID, t)
		}
	}
	views := []ActionView{}
	if len(ans.actions) > 0 {
		views, err = h.store.CreateActions(ctx, uid, plan.cid, id, ans.actions, h.now().Add(actionTTL))
		if err != nil {
			_ = h.store.DeleteMessage(ctx, uid, id) // no orphan message without the actions it promised
			return MessageView{}, err
		}
	}
	basis, model := msg.Basis, msg.Model
	am := MessageView{ID: id, Role: "assistant", Content: msg.Content, Mode: string(msg.Mode), Basis: &basis, CreatedAt: h.now(), Sources: shown, Actions: views}
	if model != "" {
		am.Model = &model
	}
	if am.Sources == nil {
		am.Sources = []SourceView{}
	}
	return am, nil
}

// persistError maps a failed save to the error the client should see.
func (h *Handler) persistError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrBadRef) { // a cited document was deleted mid-request
		httpx.WriteError(w, httpx.Conflict("source_changed", "a source document changed while answering; ask again"))
		return
	}
	h.fail(w, r, err)
}

// respond persists the assistant message and writes the reply.
func (h *Handler) respond(w http.ResponseWriter, r *http.Request, uid string, plan *askPlan, ans answer) {
	am, err := h.persist(r, uid, plan, ans)
	if err != nil {
		h.persistError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, askOut{UserMessage: plan.user, AssistantMessage: am, DroppedCitations: ans.dropped})
}

// cleanHistory prepares earlier turns for the prompt: it starts with a user turn, and citation
// markers are removed because their numbers referred to a previous question's sources.
func cleanHistory(h []Msg) []Msg {
	for len(h) > 0 && h[0].Role != "user" {
		h = h[1:]
	}
	out := make([]Msg, len(h))
	for i, m := range h {
		if m.Role == "assistant" {
			m.Content = strings.TrimSpace(citeRe.ReplaceAllString(m.Content, ""))
		}
		out[i] = m
	}
	return out
}
