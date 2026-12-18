package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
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
	pageReadingTime   time.Duration
	timedPages        int
	last              sessionSummary
}

type sessionSummary struct {
	Book      string    `json:"livro"`
	Account   string    `json:"conta,omitempty"`
	Ended     time.Time `json:"fim"`
	Minutes   int       `json:"minutos"`
	TodaySecs int       `json:"segundos_hoje,omitempty"`
	Pages     int       `json:"paginas,omitempty"`
}

func readSessionSummary(dir string) sessionSummary {
	var summary sessionSummary
	if file, err := os.Open(filepath.Join(dir, sessionFile)); err == nil {
		defer file.Close()
		if json.NewDecoder(file).Decode(&summary) != nil {
			return sessionSummary{}
		}
	}
	return summary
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
	if session.started.IsZero() {
		session.started, session.book = now, r.book.key
	}
	session.activity = now
}

func (r *reader) expireReadingSession(now time.Time) {
	activity := r.session.activity
	if !activity.IsZero() && now.Sub(activity) >= r.deviceOptions.sessionIdleLimit() {
		r.finishReadingSession(now)
	}
}

func (r *reader) finishReadingSession(end time.Time) {
	session := &r.session
	if session.started.IsZero() {
		return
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
		return
	}
	result := sessionSummary{Book: book, Ended: end, Minutes: int(duration / time.Minute)}
	if r.book != nil && book == r.book.key && r.sessionBookLinked() {
		result.Account = r.integrationSync.device.Account
		result.Pages = pages
		begin := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, end.Location())
		if start.Before(begin) {
			start = begin
		}
		result.TodaySecs = int(end.Sub(start) / time.Second)
		if session.last.Account == result.Account && !session.last.Ended.Before(begin) {
			result.TodaySecs += session.last.TodaySecs
		}
	}
	session.last = result
	// Esta referência é exclusiva da leitura local. Nunca entra no diagnóstico ou na fila.
	_ = writeAtomic(r.data, filepath.Join(r.data, sessionFile), func(file *os.File) error {
		return json.NewEncoder(file).Encode(result)
	})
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
		last.Account, last.Pages, last.TodaySecs = "", 0, 0
	}
	return last, true
}

func (r *reader) paintSessionRest(art *image.Gray, data *petPresentation, summary sessionSummary) *image.Gray {
	canvas, style := blank(), r.style
	paintMarkAt(canvas, style, image.Pt(width/2, 133), 448)
	panel := image.Rect(64, 228, 1200, 380)
	petRestPanel(canvas, panel)
	rect(canvas, image.Rect(280, 380, 316, 392), ink)
	rect(canvas, image.Rect(286, 374, 310, 386), white)
	message := r.pairingText("Este livro ainda não conta. Vincule no app FlipKin.", "This book doesn't count yet. Link it in the FlipKin app.", "Este libro aún no cuenta. Vincúlalo en la app FlipKin.")
	if summary.Account != "" {
		voice := "leitura"
		if summary.Minutes >= 30 {
			voice = "grande"
		}
		message = sessionVoices[r.language][data.Species][voice]
		if message == "" {
			message = r.pairingText("Que bom ler mais um pouco hoje.", "A little more reading today.", "Qué bien leer un poco más hoy.")
		}
	}
	for i, line := range clippedLines(style.detail, message, panel.Dx()-76) {
		centeredText(canvas, style.detail, panel, line, 290+i*48, ink)
	}
	paintRestSprite(canvas, art, petRestArt(art), image.Rect(240, 432, 1024, 946))
	centeredText(canvas, style.shelfHeading, canvas.Bounds(),
		ellipsis(style.shelfHeading, data.Name, right-margin), 1030, ink)
	if r.reading && r.book != nil && r.current >= 0 && r.current < len(r.pages) {
		progress := int(r.pages[r.current].progress)
		paintRestProgress(canvas, style, r.book.title, &progress, true)
	}
	cards := []restCard{
		{r.pairingText("Hoje", "Today", "Hoy"), "—"},
		{r.pairingText("Páginas", "Pages", "Páginas"), "—"},
		{r.pairingText("Sequência", "Streak", "Racha"), "—"},
	}
	if summary.Account != "" {
		cards[0].value = fmt.Sprintf("%d min", summary.TodaySecs/60)
		cards[1].value = fmt.Sprintf("~%d", summary.Pages)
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
