//go:build integration

package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNoteCommentsPermissionsAndModeration(t *testing.T) {
	config := integrationConfig(t, freshDatabase(t))
	config.Root = t.TempDir()
	server, err := NewServer(config)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	const noteID = "physics/光学/干涉"
	if err := server.history.indexDocument(server.db, Document{Note: Note{
		ID: noteID, Title: "干涉", Category: "physics", Course: "光学", Slug: "interference", CourseSlug: "optics",
	}}); err != nil {
		t.Fatal(err)
	}
	check := func(method, path string, body any, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		response := requestJSON(t, server, method, path, body, cookie)
		if response.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		return response
	}
	login := func(name, role string) *http.Cookie {
		t.Helper()
		const password = "FixtureComments123"
		hash, err := hashPassword(password)
		if err != nil {
			t.Fatal(err)
		}
		verifiedAt := time.Now()
		if _, err := server.users.Create(t.Context(), User{
			ID: name, Username: name, Email: name + "@example.org", EmailVerifiedAt: &verifiedAt, PasswordHash: hash, Role: role,
		}); err != nil {
			t.Fatal(err)
		}
		return firstCookie(t, check(http.MethodPost, "/api/auth/login", map[string]string{"identifier": name, "password": password}, nil, http.StatusOK))
	}
	reader := login("reader", RoleUser)
	admin := login("moderator", RoleAdmin)
	const plain = "<b>这里是纯文本</b>\n& 换行保留"
	const postPath = "/api/me/comments"
	const adminPath = "/api/admin/comments"
	publicPath := "/api/public/comments?noteId=" + url.QueryEscape(noteID)
	payload := map[string]string{"noteId": noteID, "body": plain, "requestId": "thread-1"}
	check(http.MethodPost, postPath, payload, nil, http.StatusUnauthorized)
	check(http.MethodPost, postPath, map[string]string{"noteId": noteID, "body": strings.Repeat("字", commentMaxLength+1)}, reader, http.StatusBadRequest)
	check(http.MethodGet, adminPath, nil, reader, http.StatusForbidden)

	post := func(body map[string]string, actor *http.Cookie) noteComment {
		t.Helper()
		var created noteComment
		decodeInto(t, check(http.MethodPost, postPath, body, actor, http.StatusCreated), &created)
		if created.ID <= 0 || created.CreatedAt.IsZero() {
			t.Fatalf("created comment: %+v", created)
		}
		return created
	}
	root := post(payload, reader)
	if root.Author != "reader" || root.Body != plain || !root.Own {
		t.Fatalf("created comment: %+v", root)
	}
	if retry := post(payload, reader); retry.ID != root.ID {
		t.Fatalf("retry created a second root: %+v", retry)
	}
	id := strconv.FormatInt(root.ID, 10)
	reply := post(map[string]string{"noteId": noteID, "body": "第一条回复", "replyTo": id}, admin)
	replyID := strconv.FormatInt(reply.ID, 10)
	followup := post(map[string]string{"noteId": noteID, "body": "继续追问", "replyTo": replyID}, reader)
	if reply.ThreadID != root.ID || followup.ThreadID != root.ID || followup.ReplyToID != reply.ID || followup.ReplyTo != "moderator" {
		t.Fatalf("reply did not stay in the root discussion: %+v, %+v", reply, followup)
	}
	if _, err := server.db.Exec("UPDATE notes SET slug = 'interference-v2' WHERE id = $1", noteID); err != nil {
		t.Fatal(err)
	}
	var location struct{ NoteID string }
	decodeInto(t, check(http.MethodGet, "/api/public/comments/"+replyID, nil, nil, http.StatusOK), &location)
	if location.NoteID != noteID {
		t.Fatalf("comment link after renaming: %+v", location)
	}

	var public commentDiscussion
	decodeInto(t, check(http.MethodGet, publicPath, nil, nil, http.StatusOK), &public)
	if public.Total != 3 || len(public.Comments) != 1 || public.Comments[0].Body != plain ||
		public.Comments[0].ReplyCount != 2 || public.Comments[0].Own || public.Comments[0].Note != nil {
		t.Fatalf("public comments: %+v", public)
	}
	repliesPath := "/api/public/comments/" + id + "/replies?noteId=" + url.QueryEscape(noteID)
	var replies commentPage
	decodeInto(t, check(http.MethodGet, repliesPath, nil, nil, http.StatusOK), &replies)
	if len(replies.Comments) != 2 || replies.Comments[0].ID != reply.ID || replies.Comments[1].ID != followup.ID {
		t.Fatalf("reply order: %+v", replies)
	}

	edit := map[string]string{"body": plain + "\n修正"}
	ownerPath := postPath + "/" + id
	check(http.MethodPatch, ownerPath, edit, admin, http.StatusNotFound)
	check(http.MethodPatch, ownerPath, edit, reader, http.StatusOK)
	var edited commentDiscussion
	decodeInto(t, check(http.MethodGet, publicPath, nil, reader, http.StatusOK), &edited)
	if edited.Comments[0].Body != edit["body"] || edited.Comments[0].EditedAt == nil || !edited.Comments[0].Own {
		t.Fatalf("edited comment: %+v", edited)
	}

	if _, err := server.db.Exec(`INSERT INTO note_comments (note_id, author_id, body)
		SELECT $1, 'reader', '更晚的评论' FROM generate_series(1, $2::int)`, noteID, commentPageSize); err != nil {
		t.Fatal(err)
	}
	var paginated commentDiscussion
	decodeInto(t, check(http.MethodGet, publicPath+"&focus="+replyID, nil, nil, http.StatusOK), &paginated)
	if len(paginated.Comments) != commentPageSize || paginated.Next == "" ||
		paginated.FocusThread == nil || paginated.FocusThread.ID != root.ID ||
		paginated.FocusReply == nil || paginated.FocusReply.ID != reply.ID {
		t.Fatalf("focus on a reply past the first page: %+v", paginated)
	}
	var older commentDiscussion
	decodeInto(t, check(http.MethodGet, publicPath+"&before="+paginated.Next, nil, nil, http.StatusOK), &older)
	if len(older.Comments) != 1 || older.Comments[0].ID != root.ID || older.Next != "" {
		t.Fatalf("incorrect older comments: %+v", older)
	}

	moderationPath := adminPath + "/" + id
	hide := map[string]any{"hidden": true, "reason": "等待核对"}
	check(http.MethodPatch, moderationPath, hide, reader, http.StatusForbidden)
	check(http.MethodPatch, moderationPath, map[string]any{"hidden": true}, admin, http.StatusBadRequest)
	check(http.MethodPatch, moderationPath, hide, admin, http.StatusOK)
	var hidden commentDiscussion
	decodeInto(t, check(http.MethodGet, publicPath+"&focus="+id, nil, nil, http.StatusOK), &hidden)
	if hidden.FocusThread == nil || hidden.FocusThread.Status != "hidden" || hidden.FocusThread.Body != "" ||
		hidden.FocusThread.Reason != "" || hidden.FocusThread.ReplyCount != 2 {
		t.Fatalf("hidden parent did not preserve visible replies privately: %+v", hidden.FocusThread)
	}
	var moderation commentPage
	decodeInto(t, check(http.MethodGet, adminPath+"?title="+url.QueryEscape("干涉")+"&author=reader&state=hidden&from=2000-01-01&to=2100-01-01", nil, admin, http.StatusOK), &moderation)
	if len(moderation.Comments) != 1 || moderation.Comments[0].ID != root.ID ||
		moderation.Comments[0].Reason != "等待核对" || moderation.Comments[0].Body != edit["body"] {
		t.Fatalf("moderation view: %+v", moderation)
	}
	check(http.MethodPatch, moderationPath, map[string]any{"hidden": false}, admin, http.StatusOK)
	var restored commentDiscussion
	decodeInto(t, check(http.MethodGet, publicPath+"&focus="+id, nil, nil, http.StatusOK), &restored)
	if restored.FocusThread == nil || restored.FocusThread.Body != edit["body"] {
		t.Fatalf("restored comment: %+v", restored.FocusThread)
	}
	check(http.MethodDelete, ownerPath, nil, admin, http.StatusNotFound)
	check(http.MethodDelete, ownerPath, nil, reader, http.StatusOK)
	check(http.MethodPatch, moderationPath, map[string]any{"hidden": false}, admin, http.StatusNotFound)
	var withdrawn commentDiscussion
	decodeInto(t, check(http.MethodGet, publicPath+"&focus="+id, nil, nil, http.StatusOK), &withdrawn)
	if withdrawn.FocusThread == nil || withdrawn.FocusThread.Status != "withdrawn" ||
		withdrawn.FocusThread.Body != "" || withdrawn.FocusThread.ReplyCount != 2 {
		t.Fatalf("withdrawal changed the thread: %+v", withdrawn.FocusThread)
	}
	if _, err := server.db.Exec("UPDATE notes SET draft = TRUE WHERE id = $1", noteID); err != nil {
		t.Fatal(err)
	}
	var draft commentDiscussion
	decodeInto(t, check(http.MethodGet, publicPath+"&focus="+replyID, nil, nil, http.StatusOK), &draft)
	if draft.Total != 0 || len(draft.Comments) != 0 || draft.FocusThread != nil {
		t.Fatalf("draft comments were public: %+v", draft)
	}
	check(http.MethodPost, postPath, map[string]string{"noteId": noteID, "body": "草稿下不能留言"}, reader, http.StatusNotFound)
}

func TestCommentSchemaKeepsExistingMessages(t *testing.T) {
	db, err := openDatabase(freshDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	prefix, _, _ := strings.Cut(schemaSQL, "CREATE TABLE IF NOT EXISTS note_comments")
	if _, err := db.Exec(prefix + `CREATE TABLE note_comments (
		id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
		note_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
		author_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		body TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
		created_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		t.Fatal(err)
	}
	history := NewHistory(db)
	ctx := t.Context()
	if err := history.indexDocument(db, Document{Note: Note{ID: "math/course/note", Slug: "note", Title: "笔记"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewUsers(db).Create(ctx, User{ID: "reader", Username: "reader", Email: "reader@example.org"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO note_comments(note_id,author_id,body) VALUES('math/course/note','reader','旧评论正文')"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := db.Exec(schemaSQL); err != nil {
			t.Fatal(err)
		}
	}
	page, err := history.publicDiscussion(ctx, "math/course/note", "reader", 0, 0)
	if err != nil || page.Total != 1 || len(page.Comments) != 1 || page.Comments[0].Body != "旧评论正文" || !page.Comments[0].Own {
		t.Fatalf("existing comments after migration: %+v, %v", page, err)
	}
}
