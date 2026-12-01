package app

import (
	"context"
	"slices"
	"strings"
	"time"
)

type PopularNote struct {
	ID            string `json:"id"`
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	Category      string `json:"category"`
	CategoryTitle string `json:"categoryTitle"`
	Course        string `json:"course"`
	CourseSlug    string `json:"courseSlug"`
	Views         int64  `json:"views"`
	RecentViews   int64  `json:"recentViews"`
}

type ReadingCourse struct {
	Category      string `json:"category"`
	CategoryTitle string `json:"categoryTitle"`
	Course        string `json:"course"`
	CourseSlug    string `json:"courseSlug"`
}

type DailyViews struct {
	Date  string `json:"date"`
	Views int64  `json:"views"`
}

type ReadingRank struct {
	ID    string `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
	ReadingCourse
	Views int64 `json:"views"`
}

type ReadingReport struct {
	From    string          `json:"from"`
	To      string          `json:"to"`
	Today   string          `json:"today"`
	Views   int64           `json:"views"`
	Notes   []ReadingRank   `json:"notes"`
	Courses []ReadingCourse `json:"courses"`
	Daily   []DailyViews    `json:"daily"`
}

func (h *History) RecordNoteView(noteID string) (bool, error) {
	result, err := h.db.Exec(`INSERT INTO note_views(note_id, viewed_on, views)
		SELECT id, CURRENT_DATE, 1 FROM notes WHERE id = $1 AND draft = FALSE
		ON CONFLICT (note_id, viewed_on) DO UPDATE SET views = note_views.views + 1`, noteID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

func (h *History) NoteViewCount(ctx context.Context, id string) (int64, error) {
	var views int64
	err := h.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(v.views), 0)
		FROM notes n LEFT JOIN note_views v ON v.note_id = n.id
		WHERE n.id = $1 AND n.draft = FALSE GROUP BY n.id`, id).Scan(&views)
	return views, err
}

func (h *History) PopularNotes(limit int) ([]PopularNote, error) {
	if limit <= 0 {
		limit = 6
	}
	if limit > 20 {
		limit = 20
	}
	rows, err := h.db.Query(`SELECT n.id, n.slug, n.title, n.category, n.category_title, n.course, n.course_slug,
		COALESCE(SUM(v.views), 0) AS views,
		COALESCE(SUM(v.views) FILTER (WHERE v.viewed_on >= CURRENT_DATE - 29), 0) AS recent_views
		FROM notes n LEFT JOIN note_views v ON v.note_id = n.id
		WHERE n.draft = FALSE GROUP BY n.id ORDER BY views DESC, n.title LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	notes := []PopularNote{}
	for rows.Next() {
		var note PopularNote
		if err := rows.Scan(&note.ID, &note.Slug, &note.Title, &note.Category, &note.CategoryTitle, &note.Course, &note.CourseSlug, &note.Views, &note.RecentViews); err != nil {
			return nil, err
		}
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

func (h *History) ReadingReport(ctx context.Context, days int, from, to, category, course string) (ReadingReport, error) {
	report := ReadingReport{Notes: []ReadingRank{}, Courses: []ReadingCourse{}, Daily: []DailyViews{}}
	if err := h.db.QueryRowContext(ctx, `SELECT to_char(CURRENT_DATE, 'YYYY-MM-DD')`).Scan(&report.Today); err != nil {
		return report, err
	}
	if from == "" {
		today, err := time.Parse(time.DateOnly, report.Today)
		if err != nil {
			return report, err
		}
		from, to = today.AddDate(0, 0, 1-days).Format(time.DateOnly), report.Today
	}
	report.From, report.To = from, to
	rows, err := h.db.QueryContext(ctx, `SELECT COALESCE(n.id, ''), COALESCE(MAX(n.slug), ''),
		COALESCE(MAX(n.title), ''), COALESCE(MAX(n.category), ''), COALESCE(MAX(n.category_title), ''),
		COALESCE(MAX(n.course), ''), COALESCE(MAX(n.course_slug), ''), COALESCE(to_char(v.viewed_on, 'YYYY-MM-DD'), ''),
		SUM(v.views)::bigint
		FROM note_views v JOIN notes n ON n.id = v.note_id
		WHERE n.draft = FALSE AND v.viewed_on BETWEEN $1::date AND $2::date
		  AND ($3 = '' OR n.category = $3) AND ($4 = '' OR n.course_slug = $4)
		GROUP BY GROUPING SETS ((n.id), (v.viewed_on))
		ORDER BY v.viewed_on, SUM(v.views) DESC, MAX(n.title), n.id`, from, to, category, course)
	if err != nil {
		return report, err
	}
	defer rows.Close()
	for rows.Next() {
		var note ReadingRank
		var date string
		if err := rows.Scan(&note.ID, &note.Slug, &note.Title, &note.Category, &note.CategoryTitle,
			&note.Course, &note.CourseSlug, &date, &note.Views); err != nil {
			return report, err
		}
		if date != "" {
			report.Views += note.Views
			report.Daily = append(report.Daily, DailyViews{Date: date, Views: note.Views})
		} else if note.Views > 0 {
			report.Notes = append(report.Notes, note)
		}
	}
	if err := rows.Err(); err != nil {
		return report, err
	}
	if err := rows.Close(); err != nil {
		return report, err
	}
	courses, err := h.db.QueryContext(ctx, `SELECT DISTINCT category, category_title, course, course_slug
		FROM notes WHERE draft = FALSE`)
	if err != nil {
		return report, err
	}
	defer courses.Close()
	for courses.Next() {
		var item ReadingCourse
		if err := courses.Scan(&item.Category, &item.CategoryTitle, &item.Course, &item.CourseSlug); err != nil {
			return report, err
		}
		report.Courses = append(report.Courses, item)
	}
	slices.SortFunc(report.Courses, func(a, b ReadingCourse) int {
		if result := strings.Compare(a.Category, b.Category); result != 0 {
			return result
		}
		return strings.Compare(a.Course, b.Course)
	})
	return report, courses.Err()
}
