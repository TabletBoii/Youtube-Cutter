package timeparse

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	unitsRe   = regexp.MustCompile(`^(?:(\d+(?:\.\d+)?)h)?(?:(\d+(?:\.\d+)?)m)?(?:(\d+(?:\.\d+)?)s?)?$`)
	digitsRe  = regexp.MustCompile(`^\d+$`)
	secondsRe = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
)

func Number(seconds float64) (float64, error) {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return 0, errors.New("время должно быть неотрицательным числом")
	}
	return round3(seconds), nil
}

func Parse(value string) (float64, error) {
	text := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), ",", ".")
	if text == "" {
		return 0, errors.New("время не указано")
	}
	if strings.Contains(text, ":") {
		seconds, err := parseColon(text, value)
		if err != nil {
			return 0, err
		}
		return Number(seconds)
	}
	m := unitsRe.FindStringSubmatch(text)
	if m == nil || (m[1] == "" && m[2] == "" && m[3] == "") {
		return 0, notUnderstood(value)
	}
	var parts [3]float64
	for i, g := range m[1:] {
		if g != "" {
			parts[i], _ = strconv.ParseFloat(g, 64)
		}
	}
	return Number(parts[0]*3600 + parts[1]*60 + parts[2])
}

func parseColon(text, original string) (float64, error) {
	parts := strings.Split(text, ":")
	if len(parts) > 3 {
		return 0, notUnderstood(original)
	}
	head, last := parts[:len(parts)-1], parts[len(parts)-1]
	for _, p := range head {
		if !digitsRe.MatchString(p) {
			return 0, notUnderstood(original)
		}
	}
	if !secondsRe.MatchString(last) {
		return 0, notUnderstood(original)
	}
	sec, _ := strconv.ParseFloat(last, 64)
	if sec >= 60 || (len(head) == 2 && atoi(head[1]) >= 60) {
		return 0, fmt.Errorf("в «%s» минут и секунд должно быть меньше 60", original)
	}
	total := 0.0
	for _, p := range head {
		total = total*60 + float64(atoi(p))
	}
	return total*60 + sec, nil
}

func Format(seconds float64) string {
	cs := int64(math.RoundToEven(seconds * 100))
	h, rem := cs/360000, cs%360000
	m, rem := rem/6000, rem%6000
	s, c := rem/100, rem%100
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d.%02d", h, m, s, c)
	}
	return fmt.Sprintf("%d:%02d.%02d", m, s, c)
}

func Compact(seconds float64) string {
	ds := int64(math.RoundToEven(seconds * 10))
	h, rem := ds/36000, ds%36000
	m, rem := rem/600, rem%600
	s, d := rem/10, rem%10
	sec := strconv.FormatInt(s, 10)
	if h > 0 || m > 0 {
		sec = fmt.Sprintf("%02d", s)
	}
	if d > 0 {
		sec += "." + strconv.FormatInt(d, 10)
	}
	switch {
	case h > 0:
		return fmt.Sprintf("%dh%02dm%ss", h, m, sec)
	case m > 0:
		return fmt.Sprintf("%dm%ss", m, sec)
	}
	return sec + "s"
}

func notUnderstood(value string) error {
	return fmt.Errorf("не понимаю время «%s», нужно например 1:23.5", value)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func round3(x float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 3, 64), 64)
	return r
}
