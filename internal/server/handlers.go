package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TabletBoii/yt-sound-cutter/internal/audio"
	"github.com/TabletBoii/yt-sound-cutter/internal/deps"
	"github.com/TabletBoii/yt-sound-cutter/internal/jobs"
	"github.com/TabletBoii/yt-sound-cutter/internal/timeparse"
	"github.com/TabletBoii/yt-sound-cutter/internal/youtube"
)

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	c := s.Config
	writeJSON(w, http.StatusOK, map[string]any{
		"max_clip_duration":  c.MaxClipDuration,
		"max_video_duration": c.MaxVideoDuration,
		"file_ttl_minutes":   int(c.FileTTL / time.Minute),
		"formats":            audio.FormatNames,
		"mode":               c.Mode,
		"version":            s.Version,
		"can_share":          s.lan != nil && isLocal(r),
		"can_shutdown":       s.Shutdown != nil && isLocal(r),
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	info := s.Deps.Info()
	ready := s.Deps.Ready()
	status := http.StatusOK
	if !ready {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, map[string]any{
		"app":        "yt-sound-cutter",
		"ok":         ready,
		"version":    s.Version,
		"mode":       s.Config.Mode,
		"yt_dlp":     info.YtDlpVersion,
		"ffmpeg":     info.FFmpeg,
		"deno":       info.JSRuntime == "deno",
		"js_runtime": info.JSRuntime,
	})
}

func (s *Server) videoInfo(w http.ResponseWriter, r *http.Request) {
	parsed, err := youtube.ParseURL(r.URL.Query().Get("url"))
	if err != nil {
		writeError(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !s.Deps.Ready() {
		writeError(w, capitalize(deps.ErrNotReady.Error()), http.StatusServiceUnavailable)
		return
	}
	info, err := s.YT.GetInfo(r.Context(), parsed.VideoID)
	if err != nil {
		writeError(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	var start any
	if parsed.Start != nil && *parsed.Start < info.Duration {
		start = *parsed.Start
	}
	var uploader, thumbnail any
	if info.Uploader != "" {
		uploader = info.Uploader
	}
	if info.Thumbnail != "" {
		thumbnail = info.Thumbnail
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":        info.ID,
		"title":     info.Title,
		"duration":  info.Duration,
		"uploader":  uploader,
		"thumbnail": thumbnail,
		"start":     start,
	})
}

func (s *Server) createClip(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		writeError(w, "Тело запроса слишком большое", http.StatusRequestEntityTooLarge)
		return
	}
	var body any
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, "Тело запроса должно быть JSON", http.StatusBadRequest)
		return
	}
	if _, ok := body.(map[string]any); !ok {
		writeError(w, "Тело запроса должно быть JSON-объектом", http.StatusBadRequest)
		return
	}
	var fields map[string]json.RawMessage
	json.Unmarshal(raw, &fields)
	req, msg := parseClipRequest(fields)
	if msg != "" {
		writeError(w, msg, http.StatusUnprocessableEntity)
		return
	}
	parsed, err := youtube.ParseURL(req.url)
	if err != nil {
		writeError(w, err.Error(), http.StatusBadRequest)
		return
	}

	length := req.end - req.start
	if length < 0.05 {
		writeError(w, "Конец отрезка должен быть позже начала", http.StatusUnprocessableEntity)
		return
	}
	if length > s.Config.MaxClipDuration {
		writeError(w, "Отрезок слишком длинный: максимум "+strconv.FormatFloat(s.Config.MaxClipDuration, 'g', -1, 64)+" с",
			http.StatusUnprocessableEntity)
		return
	}
	if !s.Deps.Ready() {
		writeError(w, capitalize(deps.ErrNotReady.Error()), http.StatusServiceUnavailable)
		return
	}
	job, err := s.Jobs.Submit(jobs.Params{
		VideoID:   parsed.VideoID,
		Start:     req.start,
		End:       req.end,
		Format:    req.format,
		Normalize: req.normalize,
		FadeIn:    req.fadeIn,
		FadeOut:   req.fadeOut,
	})
	if errors.Is(err, jobs.ErrQueueFull) {
		writeError(w, "Сервер занят, попробуйте через минуту", http.StatusTooManyRequests)
		return
	}
	writeJSON(w, http.StatusAccepted, job.Public())
}

func (s *Server) clipStatus(w http.ResponseWriter, r *http.Request) {
	job := s.Jobs.Get(r.PathValue("id"))
	if job == nil {
		writeError(w, "Задача не найдена или уже удалена", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, job.Public())
}

func (s *Server) clipFile(w http.ResponseWriter, r *http.Request) {
	job := s.Jobs.Get(r.PathValue("id"))
	var path, filename string
	ok := false
	if job != nil {
		path, filename, ok = job.File()
	}
	var f *os.File
	var st os.FileInfo
	if ok {
		var err error
		if f, err = os.Open(path); err == nil {
			defer f.Close()
			st, err = f.Stat()
		}
		ok = err == nil
	}
	if !ok {
		writeError(w, "Файл не найден или уже удалён", http.StatusNotFound)
		return
	}
	disposition := "attachment"
	if v := r.URL.Query().Get("inline"); v == "1" || v == "true" {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", audio.Formats[job.Params.Format].Mime)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": filename}))
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Deps.Status())
}

func (s *Server) setupRetry(w http.ResponseWriter, r *http.Request) {
	go s.Deps.Setup(s.Hub.Context())
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (s *Server) shutdown(w http.ResponseWriter, r *http.Request) {
	if s.Shutdown == nil {
		writeError(w, "Выключение недоступно", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	go s.Shutdown()
}

type clipRequest struct {
	url             string
	start, end      float64
	format          string
	normalize       bool
	fadeIn, fadeOut float64
}

var fieldNames = map[string]string{
	"url":       "Ссылка",
	"start":     "Начало",
	"end":       "Конец",
	"format":    "Формат",
	"normalize": "Нормализация",
	"fade_in":   "Плавное начало",
	"fade_out":  "Плавный конец",
}

func parseClipRequest(fields map[string]json.RawMessage) (req clipRequest, errMsg string) {
	fail := func(field, msg string) (clipRequest, string) {
		return clipRequest{}, fieldNames[field] + ": " + msg
	}

	v, ok := value(fields, "url")
	switch s, isStr := v.(string); {
	case !ok:
		return fail("url", "не указана")
	case !isStr:
		return fail("url", "должна быть строкой")
	case s == "":
		return fail("url", "не указана")
	case utf8.RuneCountInString(s) > 500:
		return fail("url", "слишком длинная")
	default:
		req.url = s
	}

	for _, field := range []string{"start", "end"} {
		v, ok := value(fields, field)
		if !ok {
			if field == "start" {
				return fail(field, "не указано")
			}
			return fail(field, "не указан")
		}
		t, err := parseTimeValue(v)
		if err != nil {
			return fail(field, err.Error())
		}
		if field == "start" {
			req.start = t
		} else {
			req.end = t
		}
	}

	req.format = "mp3"
	if v, ok := value(fields, "format"); ok {
		s, _ := v.(string)
		if _, known := audio.Formats[s]; !known {
			return fail("format", "должен быть "+strings.Join(audio.FormatNames[:len(audio.FormatNames)-1], ", ")+
				" или "+audio.FormatNames[len(audio.FormatNames)-1])
		}
		req.format = s
	}

	req.normalize = true
	if v, ok := value(fields, "normalize"); ok {
		b, isBool := v.(bool)
		if !isBool {
			return fail("normalize", "должно быть true или false")
		}
		req.normalize = b
	}

	for _, field := range []string{"fade_in", "fade_out"} {
		v, ok := value(fields, field)
		if !ok {
			continue
		}
		f, err := number(v)
		if err != nil || f < 0 || f > 10 {
			return fail(field, "должно быть числом от 0 до 10 (секунды)")
		}
		if field == "fade_in" {
			req.fadeIn = f
		} else {
			req.fadeOut = f
		}
	}
	return req, ""
}

func value(fields map[string]json.RawMessage, name string) (any, bool) {
	raw, ok := fields[name]
	if !ok {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	d.Decode(&v)
	return v, true
}

func parseTimeValue(v any) (float64, error) {
	switch t := v.(type) {
	case json.Number:
		f, err := strconv.ParseFloat(string(t), 64)
		if err != nil {
			return 0, errors.New("время должно быть неотрицательным числом")
		}
		return timeparse.Number(f)
	case string:
		return timeparse.Parse(t)
	}
	return 0, errors.New("время должно быть числом или строкой вида 1:23.5")
}

func number(v any) (float64, error) {
	switch t := v.(type) {
	case json.Number:
		return strconv.ParseFloat(string(t), 64)
	case string:
		return strconv.ParseFloat(strings.TrimSpace(t), 64)
	}
	return 0, errors.New("не число")
}

func capitalize(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	return strings.ToUpper(string(r)) + s[size:]
}
