package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func formatClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}

	total := int64(d / time.Second)
	hours := total / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}

	return fmt.Sprintf("%02d:%02d", minutes, seconds)
}

func formatCPM(cpm float64) string {
	if math.IsNaN(cpm) || math.IsInf(cpm, 0) || cpm < 0 {
		return "0"
	}

	return strconv.FormatInt(int64(math.Round(cpm)), 10)
}

func formatPercent(value float64) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "0,0%"
	}

	return strings.Replace(strconv.FormatFloat(value, 'f', 1, 64), ".", ",", 1) + "%"
}

func plural(n int, one, few, many string) string {
	abs := n
	if abs < 0 {
		abs = -abs
	}

	if abs%100 >= 11 && abs%100 <= 14 {
		return many
	}

	switch abs % 10 {
	case 1:
		return one
	case 2, 3, 4:
		return few
	default:
		return many
	}
}

func charsLabel(n int) string {
	return fmt.Sprintf("%d %s", n, plural(n, "знак", "знака", "знаков"))
}

func errorsLabel(n int) string {
	return fmt.Sprintf("%d %s", n, plural(n, "ошибка", "ошибки", "ошибок"))
}

func isLatinLetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func describeWrongRune(r rune) string {
	switch r {
	case ' ':
		return "пробел"
	case 0:
		return ""
	default:
		return "«" + string(r) + "»"
	}
}
