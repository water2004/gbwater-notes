package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func commentID(value string, optional bool) (int64, bool) {
	if value == "" && optional {
		return 0, true
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) commentViewer(w http.ResponseWriter, r *http.Request) (string, bool) {
	user, _, err := s.connect(r)
	if err != nil {
		fail(w, err)
		return "", false
	}
	if user == nil {
		return "", true
	}
	return user.ID, true
}

func (s *Server) publicComments(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	noteID := strings.TrimSpace(query.Get("noteId"))
	if !validNoteID(noteID) {
		writeError(w, http.StatusBadRequest, "invalid_note", "笔记 ID 无效")
		return
	}
	before, validBefore := commentID(query.Get("before"), true)
	focus, validFocus := commentID(query.Get("focus"), true)
	if !validBefore || !validFocus {
		writeError(w, http.StatusBadRequest, "invalid_cursor", "评论定位或分页参数无效")
		return
	}
	viewer, ok := s.commentViewer(w, r)
	if !ok {
		return
	}
	page, err := s.history.publicDiscussion(r.Context(), noteID, viewer, before, focus)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) commentReplies(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	noteID := strings.TrimSpace(query.Get("noteId"))
	if !validNoteID(noteID) {
		writeError(w, http.StatusBadRequest, "invalid_note", "笔记 ID 无效")
		return
	}
	thread, validThread := commentID(r.PathValue("id"), false)
	after, validAfter := commentID(query.Get("after"), true)
	if !validThread || !validAfter {
		writeError(w, http.StatusBadRequest, "invalid_cursor", "评论定位或分页参数无效")
		return
	}
	viewer, ok := s.commentViewer(w, r)
	if !ok {
		return
	}
	page, err := s.history.publicReplies(r.Context(), noteID, viewer, thread, after)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) commentLocation(w http.ResponseWriter, r *http.Request) {
	id, ok := commentID(r.PathValue("id"), false)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_comment", "评论 ID 无效")
		return
	}
	noteID, err := s.history.commentLocation(r.Context(), id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "comment_unavailable", "这条评论已不可用")
	case err != nil:
		fail(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"noteId": noteID})
	}
}

func (s *Server) adminComments(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filter := commentFilter{
		noteID: strings.TrimSpace(query.Get("noteId")), title: strings.TrimSpace(query.Get("title")),
		author: strings.TrimSpace(query.Get("author")), state: query.Get("state"), from: query.Get("from"), to: query.Get("to"),
	}
	if filter.noteID != "" && !validNoteID(filter.noteID) {
		writeError(w, http.StatusBadRequest, "invalid_note", "笔记 ID 无效")
		return
	}
	if !validCommentText(filter.title, 120) || !validCommentText(filter.author, 120) {
		writeError(w, http.StatusBadRequest, "invalid_filter", "标题或作者筛选最多输入 120 个字符")
		return
	}
	switch filter.state {
	case "", "visible", "hidden", "withdrawn":
	default:
		writeError(w, http.StatusBadRequest, "invalid_filter", "评论状态无效")
		return
	}
	if !validCommentDate(filter.from) || !validCommentDate(filter.to) || filter.to != "" && filter.from > filter.to {
		writeError(w, http.StatusBadRequest, "invalid_filter", "请选择有效的日期范围")
		return
	}
	before, ok := commentID(query.Get("before"), true)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_cursor", "评论分页参数无效")
		return
	}
	page, err := s.history.adminCommentPage(r.Context(), filter, before)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func validCommentDate(value string) bool {
	if value == "" {
		return true
	}
	date, err := time.Parse(time.DateOnly, value)
	return err == nil && date.Year() >= 1
}

func validCommentText(body string, max int) bool {
	return utf8.RuneCountInString(body) <= max && !strings.ContainsRune(body, 0)
}

func commentBody(raw string) string {
	return strings.TrimSpace(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(raw))
}

func (s *Server) createComment(w http.ResponseWriter, r *http.Request) {
	var input struct {
		NoteID    string `json:"noteId"`
		Body      string `json:"body"`
		ReplyTo   int64  `json:"replyTo,string"`
		RequestID string `json:"requestId"`
	}
	if err := decodeJSON(w, r, &input); err != nil || input.ReplyTo < 0 || !validCommentText(input.RequestID, 64) {
		writeError(w, http.StatusBadRequest, "invalid_request", "评论格式无效")
		return
	}
	input.NoteID = strings.TrimSpace(input.NoteID)
	if !validNoteID(input.NoteID) {
		writeError(w, http.StatusBadRequest, "invalid_note", "笔记 ID 无效")
		return
	}
	body := commentBody(input.Body)
	if body == "" || !validCommentText(body, commentMaxLength) {
		writeError(w, http.StatusBadRequest, "invalid_body", "评论内容须为 1 至 2000 个字符")
		return
	}
	if !s.throttleUser(w, r, "comment", 10, time.Minute) {
		return
	}
	comment, err := s.history.addComment(r.Context(), input.NoteID, s.currentUser(r).ID, body, input.RequestID, input.ReplyTo)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "comment_target_not_found", "笔记或回复对象已不可用")
	case err != nil:
		fail(w, err)
	default:
		writeJSON(w, http.StatusCreated, comment)
	}
}

func (s *Server) editComment(w http.ResponseWriter, r *http.Request) {
	id, ok := commentID(r.PathValue("id"), false)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_comment", "评论 ID 无效")
		return
	}
	var input struct {
		Body string `json:"body"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "评论格式无效")
		return
	}
	body := commentBody(input.Body)
	if body == "" || !validCommentText(body, commentMaxLength) {
		writeError(w, http.StatusBadRequest, "invalid_body", "评论内容须为 1 至 2000 个字符")
		return
	}
	commentMutation(w, s.history.editComment(r.Context(), id, s.currentUser(r).ID, body))
}

func (s *Server) withdrawComment(w http.ResponseWriter, r *http.Request) {
	id, ok := commentID(r.PathValue("id"), false)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_comment", "评论 ID 无效")
		return
	}
	commentMutation(w, s.history.withdrawComment(r.Context(), id, s.currentUser(r).ID))
}

func (s *Server) moderateComment(w http.ResponseWriter, r *http.Request) {
	id, ok := commentID(r.PathValue("id"), false)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_comment", "评论 ID 无效")
		return
	}
	var input struct {
		Hidden *bool  `json:"hidden"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &input); err != nil || input.Hidden == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请选择隐藏或恢复")
		return
	}
	reason := strings.TrimSpace(input.Reason)
	if !*input.Hidden {
		reason = ""
	} else if reason == "" || !validCommentText(reason, 300) {
		writeError(w, http.StatusBadRequest, "invalid_reason", "请填写 1 至 300 个字符的隐藏原因")
		return
	}
	commentMutation(w, s.history.moderateComment(r.Context(), id, *input.Hidden, reason))
}

func commentMutation(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "comment_unavailable", "评论已不可操作")
	case err != nil:
		fail(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}
