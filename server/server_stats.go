package main

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"time"
)

const topSize = 10

var (
	monthLabels     = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	weekdayLabels   = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	timeOfDayLabels = []string{"Morning", "Afternoon", "Evening", "Night"}
)

type albumCount struct {
	Album *Album
	Count int
}

type artistCount struct {
	Artist string
	Count  int
}

type bar struct {
	Label   string
	Count   int
	Percent int
}

type stats struct {
	Year       int // 0 means all time.
	Years      []int
	Plays      int
	Albums     int
	Artists    int
	TopAlbums  []albumCount
	TopArtists []artistCount
	Months     []bar
	Weekdays   []bar
	TimesOfDay []bar
	NewAlbums  []*Album
	Unplayed   []*Album
}

func (s *server) getStats(w http.ResponseWriter, r *http.Request) {
	year := time.Now().Year()
	switch y := r.URL.Query().Get("year"); y {
	case "":
	case "all":
		year = 0
	default:
		var err error
		year, err = strconv.Atoi(y)
		if err != nil {
			s.renderError(w, http.StatusBadRequest, err)
			return
		}
	}

	// NOTE: for now it's fine to just "get all" and then filter by year in memory.
	// If this were to be extended to a multi-user installation with millions of
	// records then SQL based filtering would be necessary.
	logs, err := s.db.GetLogs(r.Context(), "asc", 0, -1)
	if err != nil {
		s.renderError(w, http.StatusInternalServerError, err)
		return
	}

	albums, err := s.db.GetAlbums(r.Context(), "name", "asc", 0, -1)
	if err != nil {
		s.renderError(w, http.StatusInternalServerError, err)
		return
	}

	title := "All-Time Stats"
	if year != 0 {
		title = strconv.Itoa(year) + " Stats"
	}

	s.renderTemplate(w, http.StatusOK, "stats.html", map[string]interface{}{
		"Title": title,
		"Stats": computeStats(logs, albums, year),
	})
}

func computeStats(logs []*Log, albums []*Album, year int) *stats {
	st := &stats{Year: year}

	firstPlay := map[uint64]int{}
	albumPlays := map[uint64]*albumCount{}
	artistPlays := map[string]int{}
	months := make([]int, len(monthLabels))
	weekdays := make([]int, len(weekdayLabels))
	timesOfDay := make([]int, len(timeOfDayLabels))

	for _, l := range logs {
		// Logs of deleted albums have no album preloaded.
		if l.Album.ID == 0 {
			continue
		}

		y := l.Time.Year()
		if !slices.Contains(st.Years, y) {
			st.Years = append(st.Years, y)
		}

		if fy, ok := firstPlay[l.Album.ID]; !ok || y < fy {
			firstPlay[l.Album.ID] = y
		}

		if year != 0 && y != year {
			continue
		}

		st.Plays++
		if ac, ok := albumPlays[l.Album.ID]; ok {
			ac.Count++
		} else {
			albumPlays[l.Album.ID] = &albumCount{Album: &l.Album, Count: 1}
		}
		artistPlays[l.Album.Artist]++
		months[l.Time.Month()-1]++
		weekdays[(l.Time.Weekday()+6)%7]++
		timesOfDay[timeOfDay(l.Time.Hour())]++
	}

	slices.SortFunc(st.Years, func(a, b int) int {
		return cmp.Compare(b, a)
	})

	st.Albums = len(albumPlays)
	for _, ac := range albumPlays {
		st.TopAlbums = append(st.TopAlbums, *ac)
	}
	slices.SortFunc(st.TopAlbums, func(a, b albumCount) int {
		return cmp.Or(
			cmp.Compare(b.Count, a.Count),
			cmp.Compare(a.Album.Name, b.Album.Name),
			cmp.Compare(a.Album.Artist, b.Album.Artist),
		)
	})
	st.TopAlbums = st.TopAlbums[:min(len(st.TopAlbums), topSize)]

	st.Artists = len(artistPlays)
	for artist, count := range artistPlays {
		st.TopArtists = append(st.TopArtists, artistCount{Artist: artist, Count: count})
	}
	slices.SortFunc(st.TopArtists, func(a, b artistCount) int {
		return cmp.Or(
			cmp.Compare(b.Count, a.Count),
			cmp.Compare(a.Artist, b.Artist),
		)
	})
	st.TopArtists = st.TopArtists[:min(len(st.TopArtists), topSize)]

	st.Months = newBars(monthLabels, months)
	st.Weekdays = newBars(weekdayLabels, weekdays)
	st.TimesOfDay = newBars(timeOfDayLabels, timesOfDay)

	for _, a := range albums {
		if year != 0 && firstPlay[a.ID] == year {
			st.NewAlbums = append(st.NewAlbums, a)
		}

		// Albums added after the selected year were not in the collection yet.
		if _, ok := albumPlays[a.ID]; !ok && (year == 0 || a.CreatedAt.Year() <= year) {
			st.Unplayed = append(st.Unplayed, a)
		}
	}

	return st
}

func timeOfDay(hour int) int {
	switch {
	case hour >= 5 && hour < 12:
		return 0
	case hour >= 12 && hour < 17:
		return 1
	case hour >= 17 && hour < 22:
		return 2
	default:
		return 3
	}
}

func newBars(labels []string, counts []int) []bar {
	highest := slices.Max(counts)
	bars := make([]bar, len(counts))
	for i, count := range counts {
		bars[i] = bar{Label: labels[i], Count: count}
		if highest > 0 {
			bars[i].Percent = count * 100 / highest
		}
	}
	return bars
}
