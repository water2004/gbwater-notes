package app

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

const commentPageSize = 20
const commentMaxLength = 2000

type commentNote struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Slug  string `json:"slug"`
	Draft bool   `json:"draft"`
}

type noteComment struct {
	ID         int64        `json:"id,string"`
	ThreadID   int64        `json:"threadId,string,omitempty"`
	ReplyToID  int64        `json:"replyToId,string,omitempty"`
	Author     string       `json:"author"`
	ReplyTo    string       `json:"replyTo,omitempty"`
	Body       string       `json:"body"`
	CreatedAt  time.Time    `json:"createdAt"`
	EditedAt   *time.Time   `json:"editedAt,omitempty"`
	Status     string       `json:"status"`
	Reason     string       `json:"reason,omitempty"`
	Own        bool         `json:"own,omitempty"`
	ReplyCount int64        `json:"replyCount,omitempty"`
	Note       *commentNote `json:"note,omitempty"`
	activity   int64
}

type commentPage struct {
	Comments []noteComment `json:"comments"`
	Next     string        `json:"next,omitempty"`
}

type commentDiscussion struct {
	commentPage
	Total       int64        `json:"total"`
	FocusThread *noteComment `json:"focusThread,omitempty"`
	FocusReply  *noteComment `json:"focusReply,omitempty"`
}

type commentFilter struct {
	noteID, title, author, state, from, to string
}

const commentStatus = `CASE WHEN c.withdrawn_at IS NOT NULL THEN 'withdrawn' WHEN c.hidden_at IS NOT NULL THEN 'hidden' ELSE 'visible' END`
const commentSelect = `SELECT c.id, COALESCE(c.thread_id, 0), COALESCE(c.reply_to_id, 0),
	COALESCE(u.username, '已注销用户'), CASE WHEN target.id IS NOT NULL AND target.hidden_at IS NULL AND target.withdrawn_at IS NULL
	THEN COALESCE(reply_user.username, '已注销用户') ELSE '' END, c.body, c.created_at, c.edited_at,
	` + commentStatus + `, c.hidden_reason, COALESCE(c.author_id, ''), n.id, n.title, n.slug, n.draft`
const commentJoins = ` FROM note_comments c
	JOIN notes n ON n.id = c.note_id
	LEFT JOIN users u ON u.id = c.author_id
	LEFT JOIN note_comments target ON target.id = c.reply_to_id
	LEFT JOIN users reply_user ON reply_user.id = target.author_id`
const threadReplies = ` LEFT JOIN LATERAL (
	SELECT COUNT(*) AS count, MAX(id) AS latest FROM note_comments
	WHERE thread_id = c.id AND hidden_at IS NULL AND withdrawn_at IS NULL
) replies ON true`
const publicThreads = commentSelect + `, replies.count, GREATEST(c.id, replies.latest)` + commentJoins + threadReplies +
	` WHERE n.id = $1 AND n.draft = FALSE AND c.thread_id IS NULL AND
	((c.hidden_at IS NULL AND c.withdrawn_at IS NULL) OR replies.count > 0)`

func scanComment(row interface{ Scan(...any) error }, viewer string, admin, thread bool) (noteComment, error) {
	var c noteComment
	var note commentNote
	var authorID string
	fields := []any{&c.ID, &c.ThreadID, &c.ReplyToID, &c.Author, &c.ReplyTo, &c.Body, &c.CreatedAt, &c.EditedAt,
		&c.Status, &c.Reason, &authorID, &note.ID, &note.Title, &note.Slug, &note.Draft}
	if thread {
		fields = append(fields, &c.ReplyCount, &c.activity)
	}
	if err := row.Scan(fields...); err != nil {
		return c, err
	}
	if admin {
		c.Note = &note
	} else {
		c.Reason = ""
		if c.Status != "visible" {
			c.Author, c.Body, c.EditedAt = "", "", nil
		}
	}
	c.Own = viewer != "" && authorID == viewer && c.Status == "visible"
	return c, nil
}

func readCommentPage(rows *sql.Rows, viewer string, admin, threads bool) (commentPage, error) {
	defer rows.Close()
	page := commentPage{Comments: []noteComment{}}
	for rows.Next() {
		comment, err := scanComment(rows, viewer, admin, threads)
		if err != nil {
			return page, err
		}
		page.Comments = append(page.Comments, comment)
	}
	if len(page.Comments) > commentPageSize {
		page.Comments = page.Comments[:commentPageSize]
		last := page.Comments[commentPageSize-1]
		cursor := last.ID
		if threads {
			cursor = last.activity
		}
		page.Next = strconv.FormatInt(cursor, 10)
	}
	return page, rows.Err()
}

func (h *History) publicDiscussion(ctx context.Context, noteID, viewer string, before, focus int64) (commentDiscussion, error) {
	var result commentDiscussion
	rows, err := h.db.QueryContext(ctx, publicThreads+`
		AND ($2::bigint = 0 OR GREATEST(c.id, replies.latest) < $2)
		ORDER BY GREATEST(c.id, replies.latest) DESC LIMIT $3`, noteID, before, commentPageSize+1)
	if err != nil {
		return result, err
	}
	result.commentPage, err = readCommentPage(rows, viewer, false, true)
	if err != nil || before != 0 {
		return result, err
	}
	err = h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM note_comments c JOIN notes n ON n.id = c.note_id
		WHERE n.id = $1 AND n.draft = FALSE AND c.hidden_at IS NULL AND c.withdrawn_at IS NULL`, noteID).Scan(&result.Total)
	if err != nil || focus == 0 {
		return result, err
	}
	var root int64
	err = h.db.QueryRowContext(ctx, `SELECT COALESCE(c.thread_id, c.id) FROM note_comments c JOIN notes n ON n.id = c.note_id
		WHERE n.id = $1 AND n.draft = FALSE AND c.id = $2
		AND (c.thread_id IS NULL OR (c.hidden_at IS NULL AND c.withdrawn_at IS NULL))`, noteID, focus).Scan(&root)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	thread, err := scanComment(h.db.QueryRowContext(ctx, publicThreads+" AND c.id = $2", noteID, root), viewer, false, true)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	result.FocusThread = &thread
	if focus != root {
		reply, err := scanComment(h.db.QueryRowContext(ctx, commentSelect+commentJoins+`
			WHERE n.id = $1 AND n.draft = FALSE AND c.id = $2 AND c.hidden_at IS NULL AND c.withdrawn_at IS NULL`,
			noteID, focus), viewer, false, false)
		if err == nil {
			result.FocusReply = &reply
		} else if !errors.Is(err, sql.ErrNoRows) {
			return result, err
		}
	}
	return result, nil
}

func (h *History) publicReplies(ctx context.Context, noteID, viewer string, thread, after int64) (commentPage, error) {
	rows, err := h.db.QueryContext(ctx, commentSelect+commentJoins+`
		WHERE n.id = $1 AND n.draft = FALSE AND c.thread_id = $2 AND c.id > $3
		AND c.hidden_at IS NULL AND c.withdrawn_at IS NULL ORDER BY c.id LIMIT $4`, noteID, thread, after, commentPageSize+1)
	if err != nil {
		return commentPage{}, err
	}
	return readCommentPage(rows, viewer, false, false)
}

func (h *History) commentLocation(ctx context.Context, id int64) (string, error) {
	var noteID string
	err := h.db.QueryRowContext(ctx, `SELECT n.id FROM note_comments c JOIN notes n ON n.id = c.note_id
		WHERE c.id = $1 AND n.draft = FALSE AND (
			(c.hidden_at IS NULL AND c.withdrawn_at IS NULL) OR
			(c.thread_id IS NULL AND EXISTS (
				SELECT 1 FROM note_comments r WHERE r.thread_id = c.id AND r.hidden_at IS NULL AND r.withdrawn_at IS NULL
			))
		)`, id).Scan(&noteID)
	return noteID, err
}

func (h *History) adminCommentPage(ctx context.Context, filter commentFilter, before int64) (commentPage, error) {
	rows, err := h.db.QueryContext(ctx, commentSelect+commentJoins+`
		WHERE ($1 = '' OR n.id = $1)
		AND ($2 = '' OR strpos(lower(n.title), lower($2)) > 0)
		AND ($3 = '' OR strpos(lower(u.username), lower($3)) > 0)
		AND ($4 = '' OR `+commentStatus+` = $4)
		AND (NULLIF($5, '') IS NULL OR c.created_at >= NULLIF($5, '')::date)
		AND (NULLIF($6, '') IS NULL OR c.created_at < NULLIF($6, '')::date + 1)
		AND ($7::bigint = 0 OR c.id < $7) ORDER BY c.id DESC LIMIT $8`,
		filter.noteID, filter.title, filter.author, filter.state, filter.from, filter.to, before, commentPageSize+1)
	if err != nil {
		return commentPage{}, err
	}
	return readCommentPage(rows, "", true, false)
}

func (h *History) addComment(ctx context.Context, noteID, authorID, body, requestID string, replyTo int64) (noteComment, error) {
	var id int64
	err := h.db.QueryRowContext(ctx, `INSERT INTO note_comments (note_id, author_id, body, request_id, thread_id, reply_to_id)
		SELECT n.id, $2, $3, NULLIF($4, ''), COALESCE(target.thread_id, target.id), target.id
		FROM notes n
		LEFT JOIN note_comments target ON target.id = $5 AND target.note_id = n.id
			AND target.hidden_at IS NULL AND target.withdrawn_at IS NULL
		WHERE n.id = $1 AND n.draft = FALSE AND ($5::bigint = 0 OR target.id IS NOT NULL)
		ON CONFLICT (author_id, request_id) DO NOTHING RETURNING id`, noteID, authorID, body, requestID, replyTo).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) && requestID != "" {
		err = h.db.QueryRowContext(ctx, `SELECT c.id FROM note_comments c JOIN notes n ON n.id = c.note_id
			WHERE c.author_id = $1 AND c.request_id = $2 AND n.id = $3 AND n.draft = FALSE
			AND COALESCE(c.reply_to_id, 0) = $4`, authorID, requestID, noteID, replyTo).Scan(&id)
	}
	if err != nil {
		return noteComment{}, err
	}
	return scanComment(h.db.QueryRowContext(ctx, commentSelect+commentJoins+" WHERE c.id = $1", id), authorID, false, false)
}

func (h *History) editComment(ctx context.Context, id int64, authorID, body string) error {
	var updated int64
	return h.db.QueryRowContext(ctx, `UPDATE note_comments c SET body = $3,
		edited_at = CASE WHEN c.body IS DISTINCT FROM $3 THEN now() ELSE c.edited_at END
		FROM notes n WHERE c.id = $1 AND c.author_id = $2 AND n.id = c.note_id AND n.draft = FALSE
		AND c.withdrawn_at IS NULL AND c.hidden_at IS NULL RETURNING c.id`, id, authorID, body).Scan(&updated)
}

func (h *History) withdrawComment(ctx context.Context, id int64, authorID string) error {
	var updated int64
	return h.db.QueryRowContext(ctx, `UPDATE note_comments SET body = '', withdrawn_at = COALESCE(withdrawn_at, now()), hidden_at = NULL, hidden_reason = ''
		WHERE id = $1 AND author_id = $2 RETURNING id`, id, authorID).Scan(&updated)
}

func (h *History) moderateComment(ctx context.Context, id int64, hidden bool, reason string) error {
	var updated int64
	return h.db.QueryRowContext(ctx, `UPDATE note_comments SET hidden_at = CASE WHEN $2 THEN COALESCE(hidden_at, now()) ELSE NULL END,
		hidden_reason = $3 WHERE id = $1 AND withdrawn_at IS NULL RETURNING id`, id, hidden, reason).Scan(&updated)
}
