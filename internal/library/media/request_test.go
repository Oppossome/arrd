package media

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
)

// movieSearches records the movies that are searched for.
type movieSearches struct {
	WantedSearcher
	ids chan int64
}

func (s movieSearches) SearchNewMovie(_ context.Context, id int64) error {
	s.ids <- id
	return nil
}

func TestOnlyMissingMoviesAreSearchedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		searches := movieSearches{ids: make(chan int64, 10)}
		s := &Service{searcher: searches}
		for id, status := range map[int64]MovieStatus{
			1: MovieMissing, 2: MovieUpcoming, 3: MovieDownloading, 4: MovieDownloaded, 5: MovieUnmonitored,
		} {
			s.searchIfMissing(t.Context(), Movie{ID: id, Status: status})
		}
		synctest.Wait()
		close(searches.ids)
		var got []int64
		for id := range searches.ids {
			got = append(got, id)
		}
		if !slices.Equal(got, []int64{1}) {
			t.Errorf("searched for movies %v, want only the missing one, 1", got)
		}
	})
}
