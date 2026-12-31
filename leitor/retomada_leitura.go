package main

import (
	"context"
	"encoding/json"
	"image"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"
)

const (
	retomadaAusenciaMinima    = 72 * time.Hour
	retomadaLeituraArquivo    = "retomada-leitura.json"
	retomadaJanelaAntesAlarme = 5 * time.Second
	retomadaJanelaAposAlarme  = 90 * time.Second
)

type retomadaLeituraEstado struct {
	ativa   bool
	ref     time.Time
	agora   time.Time
	marcada bool
}

type retomadaLeituraRegistro struct {
	Referencia time.Time `json:"referencia"`
	ExibidaEm  time.Time `json:"exibida_em"`
}

type retomadaLeituraTextos struct {
	titulo, mensagem, continuar, voltar string
}

var (
	retomadaLeituraContinuar = image.Rect(212, 1040, width-212, 1160)
	retomadaLeituraVoltar    = image.Rect(212, 1210, width-212, 1330)

	// Injetável nos testes para controlar a identificação do boot.
	retomadaBootID = currentBootID
)

func (r *reader) retomadaLeituraTextos() retomadaLeituraTextos {
	return retomadaLeituraTextos{
		titulo:    r.pairingText("Que bom te ver", "Good to see you", "Qué bueno verte"),
		mensagem:  r.pairingText("Você pode continuar de onde parou.", "You can pick up where you left off.", "Puedes continuar donde lo dejaste."),
		continuar: r.pairingText("Continuar", "Continue", "Continuar"),
		voltar:    r.pairingText("Voltar duas páginas", "Go back two pages", "Volver dos páginas"),
	}
}

func (r *reader) retomadaLeituraCanvas() *image.Gray {
	canvas, style := blank(), r.style
	textos := r.retomadaLeituraTextos()
	paintMarkAt(canvas, style, image.Pt(width/2, 115), 388)
	rect(canvas, image.Rect(212, 184, width-212, 187), rule)
	centeredText(canvas, style.finishTitle, canvas.Bounds(), textos.titulo, 420, ink)
	lines := wrap(style.detail, textos.mensagem, width-224)
	if len(lines) > 2 {
		lines = lines[:2]
	}
	for i, line := range lines {
		centeredText(canvas, style.detail, canvas.Bounds(), line.text, 560+i*52, ink)
	}
	primaryButton(canvas, style.action, retomadaLeituraContinuar, textos.continuar, false)
	centeredButton(canvas, style.action, retomadaLeituraVoltar, textos.voltar, false)
	return canvas
}

func (r *reader) touchRetomadaLeitura(ctx context.Context, point image.Point) error {
	switch {
	case point.In(retomadaLeituraContinuar):
		r.encerrarRetomadaLeitura()
		return r.concluirRetomadaLeitura(ctx)
	case point.In(retomadaLeituraVoltar):
		return r.voltarDuasPaginasRetomada(ctx)
	default:
		return nil
	}
}

// O rodapé da Biblioteca tem feedback e ação próprios no laço do Oasis.
func (r *reader) libraryFooterPress(point image.Point) bool {
	return r.reading && r.settings == settingsClosed && !r.retomada.ativa && point.In(r.screenGeometry().home())
}

func (r *reader) encerrarRetomadaLeitura() {
	r.retomada = retomadaLeituraEstado{}
}

func (r *reader) concluirRetomadaLeitura(ctx context.Context) error {
	if err := r.show(ctx, true); err != nil {
		return err
	}
	r.trackReadingSession(time.Now())
	return nil
}

func (r *reader) voltarDuasPaginasRetomada(ctx context.Context) error {
	target := max(r.current-2, 0)
	if r.book == nil || len(r.pages) == 0 || r.current < 0 || r.current >= len(r.pages) || target >= len(r.pages) || target == r.current {
		r.encerrarRetomadaLeitura()
		return r.concluirRetomadaLeitura(ctx)
	}
	r.hideQuickHandle()
	r.nightHint = false
	r.readingWarning = ""
	r.current = target
	r.viewAnchor = r.pages[target].start
	r.encerrarRetomadaLeitura()
	return r.mostrarESalvarRetomada(ctx)
}

// Mesmo fluxo de salvamento de showAndSave. A sessão começa ao fechar o aviso,
// não ao acordar, para o tempo e o avanço do aviso não contarem como leitura.
func (r *reader) mostrarESalvarRetomada(ctx context.Context) error {
	if err := r.show(ctx, true); err != nil {
		return err
	}
	r.trackReadingSession(time.Now())
	r.readingPending = true
	if r.notice != r.labels.saveFailed {
		r.notice = ""
	}
	if r.canDeferPageSave() {
		r.pageSaveDue = time.Now().Add(220 * time.Millisecond)
		return nil
	}
	before := r.notice
	r.flushReading()
	if r.settings == settingsClosed && before != r.notice {
		return r.redrawReadingFooter(ctx)
	}
	return nil
}

func (r *reader) podePrepararRetomadaLeitura() bool {
	return r.reading && r.book != nil && len(r.pages) > 0 &&
		r.current >= 0 && r.current < len(r.pages) &&
		r.settings == settingsClosed && !r.touchLocked &&
		!r.positionRecovery && r.bookLink == nil && r.bookOpen == nil
}

func (r *reader) ultimaAtividadeLeitura() (time.Time, bool) {
	if r.shelf == nil {
		return time.Time{}, false
	}
	var latest time.Time
	for _, book := range r.shelf.books {
		if !book.readAt.IsZero() && book.readAt.After(latest) {
			latest = book.readAt
		}
	}
	return latest, !latest.IsZero()
}

func (r *reader) retomadaLeituraPath() string {
	return filepath.Join(r.data, retomadaLeituraArquivo)
}

func (r *reader) lerRetomadaLeitura() retomadaLeituraRegistro {
	if r.data == "" {
		return retomadaLeituraRegistro{}
	}
	file, err := os.Open(r.retomadaLeituraPath())
	if err != nil {
		return retomadaLeituraRegistro{}
	}
	defer file.Close()
	var registro retomadaLeituraRegistro
	if err := json.NewDecoder(io.LimitReader(file, 4096)).Decode(&registro); err != nil {
		return retomadaLeituraRegistro{}
	}
	if registro.Referencia.IsZero() || registro.ExibidaEm.IsZero() {
		return retomadaLeituraRegistro{}
	}
	return registro
}

func retomadaLeituraDevida(ref, now time.Time, clock deviceClock, boot string, mark retomadaLeituraRegistro) bool {
	if ref.IsZero() || now.IsZero() {
		return false
	}
	// O relógio monotônico do Linux para durante a suspensão; a ausência de
	// dias é medida pelo relógio de parede.
	ref, now = ref.Round(0), now.Round(0)
	correctedRef, uncertainRef := clock.stamp(ref, boot)
	correctedNow, uncertainNow := clock.stamp(now, boot)
	if uncertainRef || uncertainNow || ref.After(now) || correctedRef.After(correctedNow) {
		return false
	}
	if now.Sub(ref) < retomadaAusenciaMinima {
		return false
	}
	if mark.Referencia.Equal(ref) {
		return false
	}
	return true
}

func (r *reader) prepararRetomadaLeitura(now time.Time) bool {
	if r.retomada.ativa || !r.podePrepararRetomadaLeitura() {
		return false
	}
	ref, ok := r.ultimaAtividadeLeitura()
	if !ok {
		return false
	}
	if !retomadaLeituraDevida(ref, now, r.accountDevice().deviceClock, retomadaBootID(), r.lerRetomadaLeitura()) {
		return false
	}
	r.retomada = retomadaLeituraEstado{ativa: true, ref: ref.Round(0), agora: now.Round(0)}
	return true
}

func (r *reader) confirmarRetomadaLeituraExibida() {
	if !r.retomada.ativa || r.retomada.marcada {
		return
	}
	r.retomada.marcada = true
	if r.data == "" {
		return
	}
	registro := retomadaLeituraRegistro{Referencia: r.retomada.ref, ExibidaEm: r.retomada.agora}
	if err := writeAtomic(r.data, r.retomadaLeituraPath(), func(file *os.File) error {
		return json.NewEncoder(file).Encode(registro)
	}); err != nil {
		log.Printf("salvar retomada de leitura: %v", err)
	}
}

// Classificação do despertar: alarme de sincronização não é retomada de leitura.
func despertarPorAlarme(armado bool, due, now time.Time, entradaPessoa bool) bool {
	if !armado || due.IsZero() || entradaPessoa {
		return false
	}
	due, now = due.Round(0), now.Round(0)
	return !now.Before(due.Add(-retomadaJanelaAntesAlarme)) && !now.After(due.Add(retomadaJanelaAposAlarme))
}

// O sinal do alarme vale só para o despertar do próprio alarme. Um alarme que
// sincroniza e volta a dormir sem sair do descanso não pode esconder o aviso
// de um despertar da pessoa dias depois.
func alarmeDoDespertar(alarmeEm, agora time.Time) bool {
	if alarmeEm.IsZero() || agora.IsZero() {
		return false
	}
	alarmeEm, agora = alarmeEm.Round(0), agora.Round(0)
	if agora.Before(alarmeEm) {
		return false
	}
	return agora.Sub(alarmeEm) <= retomadaJanelaAposAlarme
}

func despertarParaRetomada(returningFromUSB, usbEjection, alarme, entradaPessoa bool) bool {
	if returningFromUSB || usbEjection {
		return false
	}
	return !alarme || entradaPessoa
}
