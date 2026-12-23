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
}

type askOut struct {
	UserMessage      MessageView `json:"user_message"`
	AssistantMessage MessageView `json:"assistant_message"`
	DroppedCitations int         `json:"dropped_citations"` // [n] markers the model used that matched no source; removed
}

const insufficientText = "I could not find anything relevant to this in the selected documents, so I won't guess. " +
	"Try selecting different documents, rephrasing with words that appear in your notes, or allow general knowledge " +
	"(it will be clearly labelled as not coming from your documents)."

func (h *Handler) ask(w http.ResponseWriter, r *http.Request, uid string) {
	cid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in askIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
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
		return
	}
	if h.gen == nil {
		httpx.WriteError(w, &httpx.Error{Status: 503, Code: "ai_unavailable", Message: "the AI assistant is not configured on this server; you can still search your documents"})
		return
	}
	if !h.askLim.allow(uid) {
		httpx.WriteError(w, tooMany())
		return
	}
	ctx := r.Context()
	if err := h.needConsent(ctx, uid); err != nil {
		h.fail(w, r, err)
		return
	}
	conv, err := h.store.GetConversation(ctx, uid, cid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	used, err := h.store.CountUserMessagesSince(ctx, uid, h.now().Add(-24*time.Hour))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if used >= h.daily {
		httpx.WriteError(w, &httpx.Error{Status: 429, Code: "daily_limit", Message: "you have reached today's question limit; it resets on a rolling 24-hour basis"})
		return
	}
	docs, ok := h.docSelection(w, r, uid, in.DocumentIDs)
	if !ok {
		return
	}

	history, err := h.store.RecentTurns(ctx, uid, cid, historyTurns)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	// The question is stored first so it counts towards the daily limit; it is removed again if the
	// provider fails, so a failed call does not use up the student's quota.
	userID, err := h.store.AddMessage(ctx, uid, NewMessage{ConversationID: cid, Role: "user", Content: in.Content, Mode: in.Mode}, nil)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	undo := func() { _ = h.store.DeleteMessage(context.WithoutCancel(ctx), uid, userID) }

	reading := in.Mode == ModeQuiz || in.Mode == ModeSummarise
	var picked []scored
	if reading {
		ids, err := h.store.OrderedChunkIDs(ctx, uid, docs, 2000)
		if err != nil {
			undo()
			h.fail(w, r, err)
			return
		}
		for _, id := range spread(ids, readChunks) {
			picked = append(picked, scored{ID: id})
		}
		if len(picked) == 0 {
			undo()
			httpx.WriteError(w, httpx.Validation(map[string]string{"document_ids": "upload or select a document first"}))
			return
		}
	} else {
		picked, err = h.retrieve(ctx, uid, docs, in.Content, contextChunks)
		if err != nil {
			undo()
			h.fail(w, r, err)
			return
		}
	}
	srcViews, err := h.sourceViews(ctx, uid, picked)
	if err != nil {
		undo()
		h.fail(w, r, err)
		return
	}

	userView := MessageView{ID: userID, Role: "user", Content: in.Content, Mode: string(in.Mode), Sources: []SourceView{}, CreatedAt: h.now()}

	// No evidence and general knowledge not allowed: answer deterministically, without calling the model.
	if len(srcViews) == 0 && !in.AllowGeneral {
		h.respond(w, r, uid, conv, in, userView, NewMessage{ConversationID: cid, Role: "assistant", Content: insufficientText, Mode: in.Mode, Basis: "insufficient"}, nil, srcViews, 0)
		return
	}

	srcs := make([]Source, len(srcViews))
	for i, v := range srcViews {
		srcs[i] = Source{Ref: v.Ref, Title: v.Chunk.DocumentTitle, Page: v.Chunk.Page, Text: v.Chunk.Content}
	}
	sys, msgs := BuildPrompt(in.Mode, in.Level, in.Content, srcs, in.AllowGeneral, cleanHistory(history))
	gctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	maxTokens := 1200
	if in.Mode == ModeQuiz {
		maxTokens = 1800
	}
	res, err := h.gen.Generate(gctx, GenRequest{System: sys, Messages: msgs, MaxTokens: maxTokens})
	if err != nil {
		undo()
		h.fail(w, r, err)
		return
	}
	text, refs, dropped := ParseCitations(res.Text, len(srcViews))
	basis := "insufficient"
	switch {
	case len(refs) > 0:
		basis = "grounded"
	case in.AllowGeneral:
		basis = "general"
	}
	var cited []CitedSource
	var shown []SourceView
	for _, ref := range refs {
		v := srcViews[ref-1]
		cited = append(cited, CitedSource{Ref: ref, ChunkID: v.Chunk.ID, Score: v.Score})
		shown = append(shown, v)
	}
	h.respond(w, r, uid, conv, in, userView,
		NewMessage{ConversationID: cid, Role: "assistant", Content: text, Mode: in.Mode, Basis: basis, Model: res.Model, InputTokens: res.InputTokens, OutputTokens: res.OutputTokens},
		cited, shown, dropped)
}

// respond persists the assistant message and writes the reply.
func (h *Handler) respond(w http.ResponseWriter, r *http.Request, uid string, conv Conversation, in askIn, user MessageView, msg NewMessage, cited []CitedSource, shown []SourceView, dropped int) {
	ctx := context.WithoutCancel(r.Context()) // the answer was paid for: save it even if the client went away
	id, err := h.store.AddMessage(ctx, uid, msg, cited)
	if err != nil {
		if errors.Is(err, ErrBadRef) { // a cited document was deleted mid-request
			httpx.WriteError(w, httpx.Conflict("source_changed", "a source document changed while answering; ask again"))
			return
		}
		h.fail(w, r, err)
		return
	}
	if conv.Title == defaultTitle {
		t := in.Content
		if utf8.RuneCountInString(t) > 60 {
			rs := []rune(t)
			t = string(rs[:60]) + "…"
		}
		if t, ok := validTitle(t); ok {
			_ = h.store.RenameConversation(ctx, uid, conv.ID, t)
		}
	}
	basis, model := msg.Basis, msg.Model
	am := MessageView{ID: id, Role: "assistant", Content: msg.Content, Mode: string(msg.Mode), Basis: &basis, CreatedAt: h.now(), Sources: shown}
	if model != "" {
		am.Model = &model
	}
	if am.Sources == nil {
		am.Sources = []SourceView{}
	}
	httpx.WriteJSON(w, http.StatusOK, askOut{UserMessage: user, AssistantMessage: am, DroppedCitations: dropped})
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
