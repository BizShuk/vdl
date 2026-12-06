package youtube

import (
	"fmt"
	"strings"
)

// VideoCategory maps a YouTube Data API v3 video category ID to its display name.
type VideoCategory struct {
	// ID is the numeric YouTube videoCategories.list identifier string.
	ID string
	// Name is the English category title defined by YouTube Data API v3.
	Name string
	// Assignable indicates whether standard creator uploads can normally assign this ID (1-29 except 18, 21; 30-44 are legacy/movie/show categories).
	Assignable bool
}

// VideoCategories lists all standard YouTube Data API v3 video category IDs and meanings:
//
// Assignable creator categories:
//   - 1:  Film & Animation
//   - 2:  Autos & Vehicles
//   - 10: Music
//   - 15: Pets & Animals
//   - 17: Sports
//   - 19: Travel & Events
//   - 20: Gaming
//   - 22: People & Blogs (default)
//   - 23: Comedy
//   - 24: Entertainment
//   - 25: News & Politics
//   - 26: Howto & Style
//   - 27: Education
//   - 28: Science & Technology
//   - 29: Nonprofits & Activism
//
// Non-assignable / legacy / movie & show categories:
//   - 18: Short Movies
//   - 21: Videoblogging
//   - 30: Movies
//   - 31: Anime/Animation
//   - 32: Action/Adventure
//   - 33: Classics
//   - 34: Comedy
//   - 35: Documentary
//   - 36: Drama
//   - 37: Family
//   - 38: Foreign
//   - 39: Horror
//   - 40: Sci-Fi/Fantasy
//   - 41: Thriller
//   - 42: Shorts
//   - 43: Shows
//   - 44: Trailers
var VideoCategories = []VideoCategory{
	{ID: "1", Name: "Film & Animation", Assignable: true},
	{ID: "2", Name: "Autos & Vehicles", Assignable: true},
	{ID: "10", Name: "Music", Assignable: true},
	{ID: "15", Name: "Pets & Animals", Assignable: true},
	{ID: "17", Name: "Sports", Assignable: true},
	{ID: "18", Name: "Short Movies", Assignable: false},
	{ID: "19", Name: "Travel & Events", Assignable: true},
	{ID: "20", Name: "Gaming", Assignable: true},
	{ID: "21", Name: "Videoblogging", Assignable: false},
	{ID: "22", Name: "People & Blogs", Assignable: true},
	{ID: "23", Name: "Comedy", Assignable: true},
	{ID: "24", Name: "Entertainment", Assignable: true},
	{ID: "25", Name: "News & Politics", Assignable: true},
	{ID: "26", Name: "Howto & Style", Assignable: true},
	{ID: "27", Name: "Education", Assignable: true},
	{ID: "28", Name: "Science & Technology", Assignable: true},
	{ID: "29", Name: "Nonprofits & Activism", Assignable: true},
	{ID: "30", Name: "Movies", Assignable: false},
	{ID: "31", Name: "Anime/Animation", Assignable: false},
	{ID: "32", Name: "Action/Adventure", Assignable: false},
	{ID: "33", Name: "Classics", Assignable: false},
	{ID: "34", Name: "Comedy", Assignable: false},
	{ID: "35", Name: "Documentary", Assignable: false},
	{ID: "36", Name: "Drama", Assignable: false},
	{ID: "37", Name: "Family", Assignable: false},
	{ID: "38", Name: "Foreign", Assignable: false},
	{ID: "39", Name: "Horror", Assignable: false},
	{ID: "40", Name: "Sci-Fi/Fantasy", Assignable: false},
	{ID: "41", Name: "Thriller", Assignable: false},
	{ID: "42", Name: "Shorts", Assignable: false},
	{ID: "43", Name: "Shows", Assignable: false},
	{ID: "44", Name: "Trailers", Assignable: false},
}

// CategoryInlineHelp returns a compact single-line summary of all YouTube category IDs
// and meanings for CLI flag usage text.
func CategoryInlineHelp() string {
	parts := make([]string, 0, len(VideoCategories))
	for _, c := range VideoCategories {
		parts = append(parts, fmt.Sprintf("%s=%s", c.ID, c.Name))
	}
	return strings.Join(parts, ", ")
}

// CategoryHelpBlock returns a multi-line formatted reference of all YouTube category IDs
// grouped by assignable creator categories and legacy/special categories for Cobra Long help.
func CategoryHelpBlock() string {
	var assignable, legacy []string
	for _, c := range VideoCategories {
		entry := fmt.Sprintf("  %2s = %s", c.ID, c.Name)
		if c.ID == defaultCategoryID {
			entry += " (default)"
		}
		if c.Assignable {
			assignable = append(assignable, entry)
		} else {
			legacy = append(legacy, entry)
		}
	}
	return "YouTube Category IDs (--category):\n" +
		"  Assignable:\n" +
		strings.Join(assignable, "\n") + "\n" +
		"  Legacy / Movie & Show (non-assignable in most regions):\n" +
		strings.Join(legacy, "\n")
}
