package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultSessionIdleMinutes = 5
const sessionRestWindow = 5 * time.Minute
const sessionFile = "ultima-sessao.json"

//go:embed recursos/falas-pet.json
var sessionVoicesJSON []byte

var sessionVoices = func() map[string]map[string]map[string]string {
	var result map[string]map[string]map[string]string
	_ = json.Unmarshal(sessionVoicesJSON, &result)
	return result
}()

type localReadingSession struct {
	book              string
	started, activity time.Time
	pages             int
	link              readingSessionLink
	first, latest     readingProgress
	lastLocalPath     string
	lastLocalSource   fs.FileInfo
	pageReadingTime   time.Duration
	timedPages        int
	last              sessionSummary
	daily             map[string]readingDay
}

type sessionSummary struct {
	Book      string    `json:"livro"`
	Account   string    `json:"conta,omitempty"`
	Ended     time.Time `json:"fim"`
	Minutes   int       `json:"minutos"`
	TodaySecs int       `json:"segundos_hoje,omitempty"`
	Pages     int       `json:"paginas,omitempty"`
}

type readingDay struct {
	Date    string `json:"dia"`
	Seconds int    `json:"segundos"`
}

// Keep the last linked session and the daily counters in one atomic write.
// The counters contain no book details or unlinked reading.
type sessionHistory struct {
	sessionSummary
	Daily map[string]readingDay `json:"por_conta,omitempty"`
}

func readSessionSummary(dir string) sessionSummary {
	return readSessionHistory(dir).sessionSummary
}

func readSessionHistory(dir string) sessionHistory {
	path := filepath.Join(dir, sessionFile)
	file, err := os.Open(path)
	if err != nil {
		return sessionHistory{}
	}
	var summary sessionHistory
	err = json.NewDecoder(file).Decode(&summary)
	_ = file.Close()
	if err != nil || !deviceAccount.MatchString(summary.Account) {
		// Versões anteriores gravavam em disco a última sessão sem vínculo.
		_ = os.Remove(path)
		return sessionHistory{}
	}
	return summary
}

func (r *reader) dailyReading() map[string]readingDay {
	if r.session.daily == nil {
		history := readSessionHistory(r.data)
		r.session.daily = history.Daily
		if r.session.daily == nil {
			r.session.daily = make(map[string]readingDay)
			// Older summaries only retained the total for the day they ended.
			if history.TodaySecs > 0 && !history.Ended.IsZero() {
				r.session.daily[history.Account] = readingDay{Date: history.Ended.Format(time.DateOnly), Seconds: history.TodaySecs}
			}
		}
	}
	return r.session.daily
}

func (r *reader) readingSeconds(account string, now time.Time) int {
	day := r.dailyReading()[account]
	if day.Date != now.Format(time.DateOnly) {
		return 0
	}
	return day.Seconds
}

func (r *reader) trackReadingSession(now time.Time) {
	if !r.reading || r.book == nil || r.settings == settingsBookFinish && r.finishBook.confirmed {
		return
	}
	session := &r.session
	if !session.started.IsZero() && session.book != r.book.key {
		r.finishReadingSession(now)
	} else {
		r.expireReadingSession(now)
	}
	var progress readingProgress
	if r.current >= 0 && r.current < len(r.pages) {
		progress = r.pages[r.current].progress
	}
	if session.started.IsZero() {
		session.started, session.book = now, r.book.key
		session.link, session.first = r.currentSessionLink(), progress
		if session.link.ref != "" {
			// O fecho pode ocupar a tela por várias sessões. A nova posição
			// inicial não deve apagar a passagem pela metade ainda não exibida.
			if r.current >= 0 && r.current < len(r.pages) {
				bp := r.restProgress(r.current)
				if bp >= 0 && bp < fullReadingProgress/2 {
					r.restBelowHalf(petRestTarget{account: r.integrationSync.device.Account, book: r.book.key}, true)
				}
			}
			// Load before the first sleep frame, not when the session ends.
			r.dailyReading()
		}
	}
	session.activity, session.latest = now, progress
}

func (r *reader) expireReadingSession(now time.Time) {
	activity := r.session.activity
	if !activity.IsZero() && now.Sub(activity) >= r.deviceOptions.sessionIdleLimit() {
		r.finishReadingSession(now)
	}
}

func (r *reader) finishReadingSession(end time.Time) {
	if persist := r.prepareReadingSessionEnd(end); persist != nil {
		persist()
	}
}

// Update the summary used by the rest screen before waiting for storage.
func (r *reader) prepareReadingSessionEnd(end time.Time) func() {
	r.focus = readingFocus{}
	session := &r.session
	if session.started.IsZero() {
		return nil
	}
	deadline := session.activity.Add(r.deviceOptions.sessionIdleLimit())
	if end.After(deadline) {
		end = deadline
	}
	start, book, pages := session.started, session.book, session.pages
	session.started, session.activity, session.book, session.pages = time.Time{}, time.Time{}, "", 0
	session.pageReadingTime, session.timedPages = 0, 0
	duration := end.Sub(start)
	if duration < time.Minute {
		return nil
	}
	result := sessionSummary{Book: book, Ended: end, Minutes: int(duration / time.Minute)}
	if session.link.ref != "" && session.link == r.currentSessionLink() {
		result.Account = r.integrationSync.device.Account
		result.Pages = pages
		seconds := r.readingSeconds(result.Account, start) + int(duration/time.Second)
		session.daily[result.Account] = readingDay{Date: start.Format(time.DateOnly), Seconds: seconds}
		result.TodaySecs = r.readingSeconds(result.Account, end)
	}
	session.last = result
	session.lastLocalPath, session.lastLocalSource = "", nil
	if result.Account == "" {
		// O tempo sem vínculo existe só em memória, inclusive antes de parear.
		session.lastLocalPath = r.bookPath
		if r.book != nil && book == r.book.key {
			session.lastLocalSource = r.book.source
		}
		if r.readingJournal.recording() {
			return func() { r.recordReadingDay(end) }
		}
		return nil
	}
	client, data := r.integrationSync, r.data
	link, first, latest := session.link, session.first, session.latest
	history := sessionHistory{sessionSummary: result, Daily: maps.Clone(session.daily)}
	return func() {
		r.recordReadingDay(end)
		if pages > 0 || first != latest {
			if err := client.queueReadingSession(link, start, end, first, latest); err != nil {
				log.Print("não foi possível preparar uma sessão local")
			}
		}
		if err := writeAtomic(data, filepath.Join(data, sessionFile), func(file *os.File) error {
			return json.NewEncoder(file).Encode(history)
		}); err != nil {
			log.Print("não foi possível salvar o resumo de leitura")
		}
	}
}

func (r *reader) forgetDeletedLocalSession() {
	session := &r.session
	if session.lastLocalPath == "" {
		return
	}
	info, err := os.Stat(session.lastLocalPath)
	if errors.Is(err, os.ErrNotExist) ||
		err == nil && session.lastLocalSource != nil && !sameEPUBFile(session.lastLocalSource, info) {
		session.last = sessionSummary{}
		session.lastLocalPath, session.lastLocalSource = "", nil
	}
}

func (r *reader) sessionBookLinked() bool {
	client := r.integrationSync
	if client == nil || client.device.Token == "" || r.book == nil {
		return false
	}
	path := pairingCachePath(client.statePath, client.device, "vinculos")
	key, err := integrationBookKey(r.book.partialKey, client.device.BookSecret)
	return err == nil && client.links.path == path && client.links.books[key]
}

func (r *reader) sessionRest(now time.Time) (sessionSummary, bool) {
	last := r.session.last
	current := r.book != nil && last.Book == r.book.key
	if !current || last.Minutes == 0 || now.Before(last.Ended) || now.Sub(last.Ended) > sessionRestWindow {
		return sessionSummary{}, false
	}
	if !r.sessionBookLinked() || last.Account != r.integrationSync.device.Account {
		return sessionSummary{}, false
	}
	last.TodaySecs = r.readingSeconds(last.Account, now)
	return last, true
}

func (r *reader) paintSessionRest(art *image.Gray, data *petPresentation, summary sessionSummary) *image.Gray {
	voice := "leitura"
	if summary.Minutes >= 30 {
		voice = "grande"
	}
	message := sessionVoices[r.language][data.Species][voice]
	if message == "" {
		message = r.pairingText("Que bom ler mais um pouco hoje.", "A little more reading today.", "Qué bien leer un poco más hoy.")
	}
	if totals := r.accountReadingTotals(); totals != nil {
		return r.paintSessionRestWithTotals(art, data.Name, message, totals)
	}
	canvas, style := blank(), r.style
	paintMarkAt(canvas, style, image.Pt(width/2, 133), 448)
	panel := image.Rect(64, 228, 1200, 380)
	petRestPanel(canvas, panel)
	rect(canvas, image.Rect(280, 380, 316, 392), ink)
	rect(canvas, image.Rect(286, 374, 310, 386), white)
	for i, line := range clippedLines(style.detail, message, panel.Dx()-76) {
		centeredText(canvas, style.detail, panel, line, 290+i*48, ink)
	}
	paintRestSprite(canvas, art, petRestArt(art), image.Rect(240, 432, 1024, 946))
	centeredText(canvas, style.shelfHeading, canvas.Bounds(),
		ellipsis(style.shelfHeading, data.Name, right-margin), 1030, ink)
	if r.reading && r.book != nil && r.current >= 0 && r.current < len(r.pages) {
		progress := int(r.restProgress(r.current))
		paintRestProgress(canvas, style, r.book.title, &progress, true)
	}
	cards := []restCard{
		{r.pairingText("Hoje", "Today", "Hoy"), fmt.Sprintf("%d min", summary.TodaySecs/60)},
		{r.pairingText("Páginas", "Pages", "Páginas"), fmt.Sprintf("~%d", summary.Pages)},
		{r.pairingText("Sequência", "Streak", "Racha"), "—"},
	}
	for i, card := range cards {
		x := 64 + i*380
		petRestPanel(canvas, image.Rect(x, 1260, x+358, 1478))
		card.title = strings.ToUpper(card.title)
		paintRestCard(canvas, style, card, x+24, 310)
	}
	format := "15:04"
	if r.language == "en" {
		format = "3:04 PM"
	}
	footer := r.pairingText("Atualizado hoje às %s", "Updated today at %s", "Actualizado hoy a las %s")
	centeredText(canvas, style.detail, canvas.Bounds(), fmt.Sprintf(footer, summary.Ended.Format(format)), 1614, muted)
	return canvas
}
