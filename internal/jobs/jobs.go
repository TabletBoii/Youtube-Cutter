package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TabletBoii/yt-sound-cutter/internal/audio"
	"github.com/TabletBoii/yt-sound-cutter/internal/config"
	"github.com/TabletBoii/yt-sound-cutter/internal/timeparse"
	"github.com/TabletBoii/yt-sound-cutter/internal/youtube"
)

const (
	Queued      = "queued"
	Downloading = "downloading"
	Processing  = "processing"
	Done        = "done"
	Failed      = "error"
)

var messages = map[string]string{
	Queued:      "В очереди",
	Downloading: "Скачиваю аудио с YouTube",
	Processing:  "Вырезаю и конвертирую",
	Done:        "Готово",
}

var ErrQueueFull = errors.New("очередь заполнена")

type Params struct {
	VideoID   string
	Start     float64
	End       float64
	Format    string
	Normalize bool
	FadeIn    float64
	FadeOut   float64
}

type Job struct {
	ID     string
	Params Params

	mu         sync.Mutex
	status     string
	progress   float64
	err        string
	title      string
	filePath   string
	filename   string
	finishedAt time.Time
}

func (j *Job) set(fn func(j *Job)) {
	j.mu.Lock()
	fn(j)
	j.mu.Unlock()
}

func (j *Job) active() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.status == Queued || j.status == Downloading || j.status == Processing
}

func (j *Job) File() (path, filename string, ok bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.status != Done || j.filePath == "" {
		return "", "", false
	}
	return j.filePath, j.filename, true
}

func (j *Job) Public() map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	p := j.Params
	msg := messages[j.status]
	if j.status == Failed {
		msg = j.err
	}
	data := map[string]any{
		"id":       j.ID,
		"status":   j.status,
		"progress": math.Round(j.progress*1000) / 1000,
		"message":  msg,
		"video_id": p.VideoID,
		"title":    nil,
		"start":    p.Start,
		"end":      p.End,
		"format":   p.Format,
	}
	if j.title != "" {
		data["title"] = j.title
	}
	if j.status == Done {
		data["filename"] = j.filename
		data["file_url"] = "/api/clips/" + j.ID + "/file"
	}
	return data
}

type Tools interface {
	FFmpeg() (string, error)
}

type Manager struct {
	cfg   *config.Config
	yt    *youtube.Client
	tools Tools
	log   *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc
	queue  chan *Job
	wg     sync.WaitGroup

	mu   sync.Mutex
	jobs map[string]*Job
}

func NewManager(cfg *config.Config, yt *youtube.Client, tools Tools, log *slog.Logger) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		cfg:    cfg,
		yt:     yt,
		tools:  tools,
		log:    log,
		ctx:    ctx,
		cancel: cancel,
		queue:  make(chan *Job, cfg.MaxQueue+cfg.Workers),
		jobs:   map[string]*Job{},
	}
	for range cfg.Workers {
		m.wg.Add(1)
		go m.worker()
	}
	return m
}

func (m *Manager) Submit(p Params) (*Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := 0
	for _, j := range m.jobs {
		if j.active() {
			active++
		}
	}
	if active >= m.cfg.MaxQueue+m.cfg.Workers {
		return nil, ErrQueueFull
	}
	job := &Job{ID: newID(), Params: p, status: Queued}
	m.jobs[job.ID] = job
	m.queue <- job
	return job, nil
}

func (m *Manager) Get(id string) *Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.jobs[id]
}

func (m *Manager) Active() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, j := range m.jobs {
		if j.active() {
			n++
		}
	}
	return n
}

func (m *Manager) worker() {
	defer m.wg.Done()
	for {
		select {
		case <-m.ctx.Done():
			return
		case job := <-m.queue:
			m.run(job)
		}
	}
}

func (m *Manager) run(job *Job) {
	p := job.Params
	err := m.process(job)
	job.set(func(j *Job) {
		j.finishedAt = time.Now()
		if err == nil {
			j.progress, j.status = 1, Done
			return
		}
		j.status = Failed
		var ytErr *youtube.Error
		var audioErr *audio.Error
		switch {
		case errors.As(err, &ytErr), errors.As(err, &audioErr):
			j.err = err.Error()
		case m.ctx.Err() != nil:
			j.err = "Программа выключается"
		default:
			m.log.Error("задача не выполнена", "job", j.ID, "video", p.VideoID, "err", err)
			j.err = "Внутренняя ошибка — подробности в журнале программы"
		}
	})
}

func (m *Manager) process(job *Job) error {
	p := job.Params
	job.set(func(j *Job) { j.status = Downloading })
	info, err := m.yt.GetInfo(m.ctx, p.VideoID)
	if err != nil {
		return err
	}
	job.set(func(j *Job) { j.title = info.Title })
	if info.Duration > m.cfg.MaxVideoDuration {
		return &youtube.Error{Message: "Видео слишком длинное: максимум " + strconv.Itoa(int(m.cfg.MaxVideoDuration/60)) + " мин"}
	}
	if p.Start >= info.Duration {
		return &youtube.Error{Message: "Начало отрезка за пределами видео"}
	}
	end := min(p.End, info.Duration)
	if end-p.Start < 0.05 {
		return &youtube.Error{Message: "Отрезок получился пустым"}
	}

	src, release, err := m.yt.AudioSource(m.ctx, info, p.Start, end, func(frac float64) {
		job.set(func(j *Job) { j.progress = 0.05 + 0.8*frac })
	})
	if err != nil {
		return err
	}
	defer release()

	job.set(func(j *Job) { j.status, j.progress = Processing, 0.88 })
	ffmpeg, err := m.tools.FFmpeg()
	if err != nil {
		return &audio.Error{Message: err.Error()}
	}
	format := audio.Formats[p.Format]
	dst := filepath.Join(m.cfg.ClipsDir(), job.ID+"."+format.Ext)
	err = audio.Render(m.ctx, ffmpeg, src.Path, dst, audio.Options{
		Start:     src.Offset,
		Duration:  end - p.Start,
		Format:    p.Format,
		Normalize: p.Normalize,
		FadeIn:    p.FadeIn,
		FadeOut:   p.FadeOut,
		Title:     info.Title,
	})
	if err != nil {
		return err
	}
	job.set(func(j *Job) {
		j.filePath = dst
		j.filename = SafeFilename(info.Title, 80) + " (" + timeparse.Compact(p.Start) + "-" + timeparse.Compact(end) + ")." + format.Ext
	})
	return nil
}

func (m *Manager) Cleanup() {
	ttl := m.cfg.FileTTL
	now := time.Now()
	var stale []*Job
	keep := map[string]bool{}
	m.mu.Lock()
	for id, j := range m.jobs {
		j.mu.Lock()
		if !j.finishedAt.IsZero() && now.Sub(j.finishedAt) > ttl {
			stale = append(stale, j)
			delete(m.jobs, id)
		} else if j.filePath != "" {
			keep[j.filePath] = true
		}
		j.mu.Unlock()
	}
	m.mu.Unlock()
	for _, j := range stale {
		if j.filePath != "" {
			os.Remove(j.filePath)
		}
	}
	if entries, err := os.ReadDir(m.cfg.ClipsDir()); err == nil {
		for _, e := range entries {
			path := filepath.Join(m.cfg.ClipsDir(), e.Name())
			if st, err := e.Info(); err == nil && !keep[path] && now.Sub(st.ModTime()) > ttl {
				os.Remove(path)
			}
		}
	}
	removed := m.yt.CleanupCache(ttl)
	if len(stale) > 0 || removed > 0 {
		m.log.Info("очистка", "jobs", len(stale), "cache_files", removed)
	}
}

func (m *Manager) Shutdown() {
	m.cancel()
	m.wg.Wait()
}

func (m *Manager) ExpireForTest(id string, by time.Duration) {
	if j := m.Get(id); j != nil {
		j.set(func(j *Job) { j.finishedAt = j.finishedAt.Add(-by) })
	}
}

var (
	unsafeChars = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)
	spaces      = regexp.MustCompile(`\s+`)
)

func SafeFilename(name string, limit int) string {
	name = unsafeChars.ReplaceAllString(name, " ")
	name = strings.Trim(spaces.ReplaceAllString(name, " "), " .")
	if r := []rune(name); len(r) > limit {
		name = strings.TrimRight(string(r[:limit]), " .")
	}
	if name == "" {
		return "clip"
	}
	return name
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}
