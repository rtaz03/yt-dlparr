package ytdlp

import (
	"regexp"
	"strconv"
	"strings"
)

type RetryEvent struct {
	Attempt int
	Max     int
}

func (RetryEvent) isEvent() {}

var (
	retryLine   = regexp.MustCompile(`\. Retrying(?: fragment \d+)? \((\d{1,4})/(\d{1,4})\)\.\.\.$`)
	chatterTag  = regexp.MustCompile(`^\[[A-Za-z0-9_:+-]+\] `)
	liveSkipEnd = " does not pass filter (!is_live), skipping .."
)

var chatterPrefixes = []string{
	"Sleeping ",
	"Aborting remaining downloads",
	"Deleting original file ",
	"Deleting existing file",
}

func ParseRetry(line string) (RetryEvent, bool) {
	m := retryLine.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
	if m == nil {
		return RetryEvent{}, false
	}
	attempt, _ := strconv.Atoi(m[1])
	limit, _ := strconv.Atoi(m[2])
	if attempt < 1 || limit < 1 {
		return RetryEvent{}, false
	}
	return RetryEvent{Attempt: attempt, Max: limit}, true
}

func IsChatter(line string) bool {
	if chatterTag.MatchString(line) {
		return true
	}
	for _, p := range chatterPrefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}

func IsLiveSkip(line string) bool {
	line = strings.TrimSuffix(line, "\r")
	return strings.HasPrefix(line, "[download] ") && strings.HasSuffix(line, liveSkipEnd)
}
