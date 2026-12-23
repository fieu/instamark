package app

import (
	"strconv"
	"strings"

	"instamark/internal/video"
)

// choice is one of the options of a menu: the value saved, and its name.
type choice struct{ value, name string }

// limits are the file sizes to choose from, in megabytes of a million bytes,
// the smaller of the two that sites may mean.
var limits = []choice{
	{"", "Original quality"},
	{"10", "Under 10 MB"},
	{"20", "Under 20 MB"},
	{"50", "Under 50 MB"},
}

// The least and the most that a limit typed instead may be.
const minLimit, maxLimit = 8, 250

// parseLimit reads a limit typed as a whole number of megabytes. ok is false
// for one that is not to be used.
func parseLimit(text string) (limit string, ok bool) {
	mb, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || mb < minLimit || mb > maxLimit {
		return "", false
	}
	return strconv.Itoa(mb), true
}

// speeds are x264's presets to choose from, and the video chip.
var speeds = []choice{
	{video.OnChip, "Fast"},
	{video.DefaultSpeed, "Balanced"},
	{"slow", "Best quality"},
}

func nameOf(choices []choice, value string) string {
	for _, c := range choices {
		if c.value == value {
			return c.name
		}
	}
	return ""
}

// valid returns value if it is one of choices, else the fallback.
func valid(choices []choice, value, fallback string) string {
	for _, c := range choices {
		if c.value == value {
			return value
		}
	}
	return fallback
}

func newEncoding(limit, speed string) video.Encoding {
	mb, _ := strconv.ParseInt(limit, 10, 64)
	return video.Encoding{Limit: mb * 1_000_000, Speed: speed}
}
