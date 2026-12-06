package email

import (
	"fmt"
	"strings"
	"time"
)

type durationLabels struct {
	singular    [4]string
	plural      [4]string
	conjunction string
}

var localizedDurationLabels = map[string]durationLabels{
	"en": {
		singular:    [4]string{"day", "hour", "minute", "second"},
		plural:      [4]string{"days", "hours", "minutes", "seconds"},
		conjunction: "and",
	},
	"pt": {
		singular:    [4]string{"dia", "hora", "minuto", "segundo"},
		plural:      [4]string{"dias", "horas", "minutos", "segundos"},
		conjunction: "e",
	},
	"ca": {
		singular:    [4]string{"dia", "hora", "minut", "segon"},
		plural:      [4]string{"dies", "hores", "minuts", "segons"},
		conjunction: "i",
	},
}

func formatDuration(duration time.Duration, locale string) string {
	labels := localizedDurationLabels[locale]
	seconds := max(int64(duration/time.Second), 0)
	if duration > 0 && duration%time.Second != 0 {
		seconds++
	}

	parts := make([]string, 0, 4)
	for index, unitSeconds := range [...]int64{24 * 60 * 60, 60 * 60, 60, 1} {
		count := seconds / unitSeconds
		seconds %= unitSeconds
		if count == 0 {
			continue
		}

		label := labels.plural[index]
		if count == 1 {
			label = labels.singular[index]
		}

		parts = append(parts, fmt.Sprintf("%d %s", count, label))
	}

	if len(parts) == 0 {
		return "0 " + labels.plural[3]
	}

	if len(parts) == 1 {
		return parts[0]
	}

	last := len(parts) - 1
	return strings.Join(parts[:last], ", ") + " " + labels.conjunction + " " + parts[last]
}
