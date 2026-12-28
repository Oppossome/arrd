package media

import (
	"testing"
	"time"

	"generic-arr-project/internal/store/db"
)

func TestSeriesFromRowCounts(t *testing.T) {
	s := &Service{now: func() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }}
	str := func(v string) *string { return &v }
	size := func(v int64) *int64 { return &v }
	double := str("/t/s01e01-e02.mkv")
	got := s.seriesFromRow(db.Series{Rating: new(float64)}, []db.Episode{
		{Season: 1, Episode: 1, Monitored: true, AirDate: str("2026-10-01"), FilePath: double, FileSize: size(700)},
		{Season: 1, Episode: 2, Monitored: true, AirDate: str("2026-10-08"), FilePath: double, FileSize: size(700)},
		{Season: 1, Episode: 3, Monitored: true, AirDate: str("2026-10-15")},
		{Season: 1, Episode: 4, AirDate: str("2026-10-22")},                  // skipped by the user
		{Season: 1, Episode: 5, Monitored: true, AirDate: str("2026-11-30")}, // still to air
		{Season: 1, Episode: 6, Monitored: true},                             // no date yet
	})
	if len(got.Seasons) != 1 {
		t.Fatalf("seasons = %+v", got.Seasons)
	}
	if st := got.Seasons[0]; st.Aired != 4 || st.Downloaded != 2 || st.Missing != 1 || st.Upcoming != 1 {
		t.Errorf("season = %+v, want 4 aired, 2 downloaded, 1 missing, 1 upcoming", st)
	}
	if got.SizeOnDisk != 700 {
		t.Errorf("size = %d, want the double episode's file counted once", got.SizeOnDisk)
	}
	if got.Rating != nil {
		t.Errorf("rating = %v, want none without votes", *got.Rating)
	}
}
