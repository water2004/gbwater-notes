//go:build integration

package app

import "testing"

func TestReadingReportSharesRangeAcrossRankAndTrend(t *testing.T) {
	history, err := OpenHistory(freshDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	defer history.Close()
	for _, note := range []Note{
		{ID: "one", Slug: "one", Title: "One", Category: "math", CourseSlug: "algebra"},
		{ID: "two", Slug: "two", Title: "Two", Category: "physics", CourseSlug: "optics"},
		{ID: "draft", Slug: "draft", Title: "Draft", Category: "math", CourseSlug: "algebra", Draft: true},
	} {
		if err := history.indexDocument(history.db, Document{Note: note}); err != nil {
			t.Fatal(err)
		}
	}
	_, err = history.db.Exec(`INSERT INTO note_views VALUES
		('one', '2026-11-01', 300), ('one', '2026-12-01', 3), ('one', '2026-12-02', 2),
		('two', '2026-12-01', 7), ('draft', '2026-12-01', 50)`)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if views, err := history.NoteViewCount(ctx, "one"); err != nil || views != 305 {
		t.Fatalf("overall views: %d, %v", views, err)
	}
	report, err := history.ReadingReport(ctx, 0, "2026-12-01", "2026-12-02", "", "")
	if err != nil || report.Views != 12 || len(report.Notes) != 2 || report.Notes[0].ID != "two" ||
		len(report.Daily) != 2 || report.Daily[0] != (DailyViews{Date: "2026-12-01", Views: 10}) {
		t.Fatalf("whole report: %+v, %v", report, err)
	}
	filtered, err := history.ReadingReport(ctx, 0, "2026-12-02", "2026-12-02", "math", "algebra")
	if err != nil || filtered.Views != 2 || len(filtered.Notes) != 1 || filtered.Notes[0].ID != "one" ||
		len(filtered.Courses) != 2 || len(filtered.Daily) != 1 {
		t.Fatalf("filtered report: %+v, %v", filtered, err)
	}
}
