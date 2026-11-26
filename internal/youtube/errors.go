package youtube

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

var (
	ansiRe  = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	errorRe = regexp.MustCompile(`^ERROR:\s*`)
)

func (e *Error) Known() bool {
	for _, prefix := range knownPrefixes {
		if strings.HasPrefix(e.Message, prefix) {
			return true
		}
	}
	return false
}

var knownPrefixes = []string{
	"YouTube просит подтвердить",
	"Видео приватное",
	"У видео возрастное",
	"Видео недоступно",
	"Видео доступно только",
	"Идёт прямая трансляция",
	"Трансляция ещё не началась",
	"Видео слишком длинное",
	"Начало отрезка",
	"Отрезок получился",
	"Нужна ссылка",
	"В ссылке не найден",
}

func HumanizeError(output string) string {
	raw := strings.TrimSpace(ansiRe.ReplaceAllString(output, ""))
	if i := strings.Index(raw, "ERROR:"); i > 0 {
		raw = raw[i:]
	}
	msg := errorRe.ReplaceAllString(raw, "")
	low := strings.ToLower(msg)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("confirm you") && has("bot"):
		return "YouTube просит подтвердить, что запрос не от бота. Подключите cookies " +
			"(переменная COOKIES_FILE) или смените IP/прокси"
	case has("private video"):
		return "Видео приватное — доступ есть только у владельца"
	case has("age-restricted", "age restricted", "confirm your age", "inappropriate for some users"):
		return "У видео возрастное ограничение — нужны cookies аккаунта (COOKIES_FILE)"
	case has("not available in your country") || (has("geo") && has("restrict")):
		return "Видео недоступно в стране, где работает программа"
	case has("members-only", "join this channel"):
		return "Видео доступно только спонсорам канала"
	case has("video unavailable", "has been removed", "does not exist"):
		return "Видео недоступно: удалено или ссылка неверная"
	case has("requested format is not available"):
		return "YouTube не отдал аудиодорожку. Программа проверит обновление yt-dlp — попробуйте ещё раз через минуту"
	}
	short, _, _ := strings.Cut(msg, "\n")
	short = strings.TrimSpace(short)
	if short == "" {
		short = "yt-dlp завершился с ошибкой"
	}
	if utf8.RuneCountInString(short) > 300 {
		short = string([]rune(short)[:300]) + "…"
	}
	return "Не удалось получить видео: " + short
}
