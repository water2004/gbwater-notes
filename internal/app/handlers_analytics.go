package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"
)

func (s *Server) noteViewCount(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !validNoteID(id) {
		writeError(w, http.StatusBadRequest, "invalid_note", "笔记 ID 无效")
		return
	}
	views, err := s.history.NoteViewCount(r.Context(), id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "note_not_found", "公开笔记不存在")
	case err != nil:
		fail(w, err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]int64{"views": views})
	}
}

func (s *Server) readingReport(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	from, to := query.Get("from"), query.Get("to")
	days := 30
	if from != "" || to != "" {
		start, startErr := time.Parse(time.DateOnly, from)
		end, endErr := time.Parse(time.DateOnly, to)
		if startErr != nil || endErr != nil || start.After(end) || start.Year() < 1 {
			writeError(w, http.StatusBadRequest, "invalid_range", "请选择有效的起止日期")
			return
		}
	} else if query.Has("days") {
		days, _ = strconv.Atoi(query.Get("days"))
		switch days {
		case 1, 7, 30, 90:
		default:
			writeError(w, http.StatusBadRequest, "invalid_range", "请选择今天、近 7 天、近 30 天或近 90 天")
			return
		}
	}
	category, course := query.Get("category"), query.Get("course")
	if category != "" && !validCategoryID(category) || course != "" && !validSlug(course) {
		writeError(w, http.StatusBadRequest, "invalid_filter", "学科或课程筛选无效")
		return
	}
	report, err := s.history.ReadingReport(r.Context(), days, from, to, category, course)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, report)
}
