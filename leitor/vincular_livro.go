package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"maps"
	"net/http"
	"os"
	"regexp"
)

var bookLinkUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

var errBookMetadata = errors.New("dados do livro inválidos")

// Keep titles local to the notice. Error logs must not contain the library.
type bookMetadataError struct{ title string }

func (*bookMetadataError) Error() string { return errBookMetadata.Error() }
func (*bookMetadataError) Unwrap() error { return errBookMetadata }

func (r *reader) bookMetadataNotice(title string) string {
	name := cleanLinkText(title, 280)
	if name == "" {
		name = r.pairingText("Livro sem título", "Untitled book", "Libro sin título")
	} else if r.style != nil {
		name = ellipsis(r.style.detail, name, (right-margin)/2)
	}
	return fmt.Sprintf(r.pairingText("Corrija os dados de “%s” no EPUB e tente de novo.", "Fix the details for “%s” in the EPUB and try again.", "Corrige los datos de «%s» en el EPUB e inténtalo de nuevo."), name)
}

func (r *reader) bookLinkHint() string {
	return r.pairingText("Sem vínculo, este livro não conta nas estatísticas.", "Unlinked books don’t count toward your stats.", "Sin vínculo, este libro no cuenta en las estadísticas.")
}

type bookLinkRequest struct {
	Key    string `json:"chave_livro"`
	Card   string `json:"ficha_id,omitempty"`
	Title  string `json:"titulo"`
	Author string `json:"autor,omitempty"`
	ISBN   string `json:"isbn,omitempty"`
	Format string `json:"formato"`
}

type bookLinkCandidate struct {
	Card   string `json:"ficha_id"`
	Title  string `json:"titulo"`
	Author string `json:"autor"`
}

type bookLinkResponse struct {
	Status    string             `json:"situacao"`
	Candidate *bookLinkCandidate `json:"candidato"`
	Reference string             `json:"vinculo_ref"`
}

type bookLinkResult struct {
	request bookLinkRequest
	bookLinkResponse
	device pairedDevice
	err    error
}

type bookLinkView struct {
	entry      shelfBook
	suggestion bookLinkResult
	work       <-chan bookLinkResult
	cancel     context.CancelFunc
	key        string
	notice     string
}

var (
	bookLinkRead   = image.Rect(232, 1110, 1032, 1230)
	bookLinkAction = image.Rect(232, 1250, 1032, 1370)
)

func bookLinkHomeArea(totals *readingTotals) image.Rectangle {
	if totals != nil {
		return image.Rect(232, 1378, 1032, 1474)
	}
	return image.Rect(232, 1534, 1032, 1644)
}

func (r *reader) canLinkBooks() bool {
	return r.integrationSync != nil && r.integrationSync.api != nil && r.accountDevice().Token != ""
}

func (r *reader) canLinkHomeBook() bool {
	if !r.canLinkBooks() || !r.shelfShowsReadingDetails() {
		return false
	}
	device := r.accountDevice()
	key, err := integrationBookKey(r.book.partialKey, device.BookSecret)
	links := r.integrationSync.links
	return err == nil && !(links.path == pairingCachePath(r.integrationSync.statePath, device, "vinculos") && links.books[key])
}

func (r *reader) shelfBookLinkKey(entry shelfBook) string {
	if entry.info == nil {
		return ""
	}
	file, err := os.Open(entry.path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !sameEPUBFile(entry.info, info) {
		return ""
	}
	partial, err := legacyBookKey(file, info.Size())
	if err != nil {
		return ""
	}
	key, _ := integrationBookKey(partial, r.accountDevice().BookSecret)
	return key
}

func (r *reader) bookLinkKnown(view *bookLinkView) bool {
	if view.suggestion.Status == "confirmado" || view.suggestion.Status == "ja_vinculado" {
		return true
	}
	client := r.integrationSync
	return client != nil && view.key != "" && client.device.Token != "" &&
		client.links.path == pairingCachePath(client.statePath, client.device, "vinculos") && client.links.books[view.key]
}

func (r *reader) bookLinkActionAvailable(view *bookLinkView) bool {
	return r.canLinkBooks() && view.work == nil && !r.bookLinkKnown(view) &&
		view.suggestion.Status != "ambiguo" && view.suggestion.Status != "vinculado_em_outra_edicao"
}

func (r *reader) showBookLinkEntry(ctx context.Context, index int, home bool) error {
	r.cancelBookOpen()
	entry := r.shelf.books[index]
	view := &bookLinkView{entry: entry, key: r.shelfBookLinkKey(entry)}
	if !home && (view.key == "" || r.bookLinkKnown(view)) {
		return r.openShelfBook(ctx, index)
	}
	r.bookLink = view
	if home && r.bookLinkActionAvailable(r.bookLink) {
		return r.requestBookLink(ctx, false)
	}
	return r.show(ctx, false)
}

func (sync *integrationSync) requestBookLink(ctx context.Context, entry shelfBook, previous bookLinkRequest) (result bookLinkResult) {
	result.device = sync.device
	release, err := sync.acquireSend(ctx)
	if err != nil {
		result.err = err
		return
	}
	defer release()
	if sync.statePath != "" {
		device, err := loadPairedDevice(sync.statePath)
		if err != nil || !device.samePairing(sync.device) {
			result.err = errDeviceStateChanged
			return
		}
	}
	checkFile := func() error {
		info, err := os.Stat(entry.path)
		if err != nil || !sameEPUBFile(entry.info, info) {
			return errors.New("o EPUB mudou desde a abertura")
		}
		return nil
	}
	if result.err = checkFile(); result.err != nil {
		return
	}
	key, metadata, err := sync.bookMetadata(entry, nil)
	if err != nil {
		result.err = err
		return
	}
	if result.err = checkFile(); result.err != nil {
		return
	}
	result.request = bookLinkRequest{Key: key, Title: cleanLinkText(epubTitle(metadata), 280), Author: cleanLinkText(epubAuthor(metadata), 200), ISBN: epubISBN(metadata), Format: "epub"}
	if result.request.Title == "" || (previous.Card != "" && !bookLinkUUID.MatchString(previous.Card)) {
		result.err = errBookMetadata
		return
	}
	route := "vinculos/sugestao"
	if previous.Card != "" {
		result.request.Card = previous.Card
		if result.request != previous {
			result.err = errors.New("o EPUB mudou desde a sugestão")
			return
		}
		route = "vinculos/confirmar"
	}
	if result.err = sync.api.post(ctx, route, sync.device.Token, result.request, &result.bookLinkResponse); result.err != nil {
		return
	}
	switch result.Status {
	case "sugerido":
		if previous.Card != "" {
			result.Status = "sugestao_alterada"
			return
		}
		if result.Candidate != nil && bookLinkUUID.MatchString(result.Candidate.Card) && result.Candidate.Title != "" {
			return
		}
	case "confirmado":
		if previous.Card != "" && bookLinkUUID.MatchString(result.Reference) {
			return
		}
	case "ja_vinculado":
		if previous.Card != "" {
			result.Status = "vinculado_em_outra_edicao"
			return
		}
		if bookLinkUUID.MatchString(result.Reference) {
			return
		}
	case "ambiguo", "sem_ficha":
		return
	}
	result.err = errors.New("resposta de vínculo inválida")
	return
}

func (r *reader) requestBookLink(ctx context.Context, confirm bool) error {
	view := r.bookLink
	if !r.bookLinkActionAvailable(view) || !r.canLinkBooks() {
		return nil
	}
	if blocked := r.onlineBlock(); blocked != "" {
		view.notice = blocked
		return r.show(ctx, false)
	}
	var previous bookLinkRequest
	if confirm {
		if !view.suggestion.device.samePairing(r.accountDevice()) {
			view.suggestion = bookLinkResult{}
			view.notice = r.pairingText("A conta mudou. Consulte a edição novamente.", "The account changed. Look up the edition again.", "La cuenta cambió. Busca la edición otra vez.")
			return r.show(ctx, false)
		}
		previous = view.suggestion.request
		previous.Card = view.suggestion.Candidate.Card
	}
	worker, entry := *r.integrationSync, view.entry
	results := make(chan bookLinkResult, 1)
	view.work, view.notice = results, ""
	if err := r.show(ctx, false); err != nil {
		view.work = nil
		return err
	}
	background, cancel := context.WithCancel(ctx)
	view.cancel = cancel
	go func() { results <- worker.requestBookLink(background, entry, previous) }()
	return nil
}

func (r *reader) bookLinkWork() <-chan bookLinkResult {
	if r.bookLink != nil {
		return r.bookLink.work
	}
	return nil
}

func (r *reader) finishBookLink(ctx context.Context, result bookLinkResult, redraw bool) error {
	view := r.bookLink
	if view == nil {
		return nil
	}
	if view.cancel != nil {
		view.cancel()
		view.cancel = nil
	}
	view.work = nil
	switch {
	case errors.Is(result.err, errDeviceStateChanged) || !result.device.samePairing(r.accountDevice()):
		view.suggestion = bookLinkResult{}
		view.notice = r.pairingText("A conta mudou. Consulte a edição novamente.", "The account changed. Look up the edition again.", "La cuenta cambió. Busca la edición otra vez.")
	case errors.Is(result.err, errDeviceToken):
		view.suggestion = bookLinkResult{}
		if r.data != "" {
			r.integrationSync.dataDir = r.data
		}
		// clearPairing confere o pareamento em disco sob a trava da fila.
		if err := r.integrationSync.clearPairing(true); err != nil {
			r.refreshAccount()
		}
		r.reloadOpenBookAnnotations()
		if err := r.clearAutoSync(); err != nil {
			log.Printf("limpar sincronização automática após revogação: %v", err)
		}
		switch {
		case r.accountDevice().Revoked:
			view.notice = r.revokedMessage()
		case !result.device.samePairing(r.accountDevice()):
			view.notice = r.pairingText("A conta mudou. Consulte a edição novamente.", "The account changed. Look up the edition again.", "La cuenta cambió. Busca la edición otra vez.")
		default:
			view.notice = r.pairingText("Pareamento revogado. Não foi possível atualizar o Reader. Verifique o armazenamento.", "Pairing revoked. Could not update the Reader. Check storage.", "Emparejamiento revocado. No se pudo actualizar el Reader. Revisa el almacenamiento.")
		}
	case errors.Is(result.err, errUpdateReader):
		r.updateRequired = true
		view.notice = r.updateMessage()
	case errors.Is(result.err, errBookMetadata), errors.Is(result.err, deviceHTTPError(http.StatusUnprocessableEntity)):
		view.suggestion = bookLinkResult{}
		view.notice = r.bookMetadataNotice(view.entry.title)
	case errors.Is(result.err, deviceHTTPError(http.StatusNotFound)):
		view.notice = r.pairingText("O vínculo pelo Reader ainda não está disponível. Você pode vincular pelo app.", "Linking on the Reader is not available yet. You can link in the app.", "El vínculo en el Reader aún no está disponible. Puedes vincular en la app.")
	case result.err != nil:
		view.notice = r.pairingText("Vínculo indisponível. Confira o Wi-Fi e tente de novo.", "Linking is unavailable. Check Wi-Fi and try again.", "No se puede vincular. Revisa el Wi-Fi e inténtalo otra vez.")
	default:
		view.suggestion = result
		if result.Reference != "" && (result.Status == "confirmado" || result.Status == "ja_vinculado") {
			client := r.integrationSync
			books, refs := maps.Clone(client.links.books), maps.Clone(client.links.refs)
			if books == nil {
				books = make(map[string]bool)
			}
			if refs == nil {
				refs = make(map[string]string)
			}
			books[result.request.Key], refs[result.request.Key] = true, result.Reference
			if err := client.applyEditionLinks(books, refs, nil, nil); err != nil {
				return err
			}
			if client.queue.filename != "" {
				volume := r.book
				if volume == nil || r.bookPath != view.entry.path || !sameEPUBFile(view.entry.info, volume.source) {
					var err error
					volume, err = openBookContext(ctx, view.entry.path)
					if err != nil {
						return err
					}
				}
				key, err := integrationBookKey(volume.partialKey, client.device.BookSecret)
				if err != nil || key != result.request.Key {
					return errBookMetadata
				}
				r.captureBookBase(volume, result.Reference)
			}
		}
	}
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}

func (r *reader) bookLinkCaption() string {
	return r.pairingText("Ligar à conta", "Link account", "Vincular cuenta")
}

func (r *reader) bookLinkSkipLabel() string {
	return r.pairingText("Agora não", "Not now", "Ahora no")
}

func (r *reader) bookLinkCanvas() *image.Gray {
	view := r.bookLink
	canvas := blank()
	paintSettingsHeader(canvas, r.style, r.pairingText("Vínculo do livro", "Book link", "Vínculo del libro"))
	r.paintReaderBattery(canvas)
	linked := r.bookLinkKnown(view)
	if view.suggestion.Status == "" && view.work == nil && view.notice == "" {
		cover := view.entry.panelCover
		if cover == nil {
			cover = view.entry.slotCover
		}
		bounds := image.Rect(428, 445, 836, 1043)
		if cover != nil && (cover.Bounds().Dx() > bounds.Dx() || cover.Bounds().Dy() > bounds.Dy()) {
			cover = fitShelfCover(cover, bounds.Size())
		}
		paintShelfCover(canvas, r.style, view.entry.title, cover, bounds, r.deviceOptions.Dark)
		if !linked {
			centeredText(canvas, r.style.settingsDetail, canvas.Bounds(), r.bookLinkHint(), 1430, muted)
		}
	}
	centeredText(canvas, r.style.shelfHeading, canvas.Bounds(), ellipsis(r.style.shelfHeading, view.entry.title, right-margin), 332, ink)
	centeredText(canvas, r.style.detail, canvas.Bounds(), ellipsis(r.style.detail, view.entry.author, right-margin), 390, muted)
	detail := view.notice
	if detail == "" {
		switch {
		case view.work != nil:
			detail = r.pairingText("Consultando o FlipKin…", "Contacting FlipKin…", "Conectando con FlipKin…")
		case view.suggestion.Status == "sugestao_alterada":
			detail = r.pairingText("A edição sugerida mudou. Consulte novamente.", "The suggested edition changed. Look it up again.", "La edición sugerida cambió. Búscala otra vez.")
		case linked:
			if view.suggestion.Status == "confirmado" {
				detail = r.pairingText("Vínculo confirmado. Sua posição foi preservada.", "Book linked. Your reading position was kept.", "Vínculo confirmado. Se conservó tu posición.")
			} else if view.suggestion.Status != "" {
				detail = r.pairingText("Este livro já está vinculado.", "This book is already linked.", "Este libro ya está vinculado.")
			}
		case view.suggestion.Status == "vinculado_em_outra_edicao" || view.suggestion.Status == "ambiguo":
			detail = r.pairingText("Abra a Biblioteca no app e confira o aviso dos livros do Reader.", "Open Library in the app and check the notice about Reader books.", "Abre la Biblioteca en la app y revisa el aviso de los libros del Reader.")
		case view.suggestion.Status == "sem_ficha":
			detail = r.pairingText("Adicione a edição à biblioteca do app e tente de novo.", "Add the edition to the app library and try again.", "Añade la edición a la biblioteca de la app e inténtalo otra vez.")
		}
	}
	if candidate := view.suggestion.Candidate; view.suggestion.Status == "sugerido" && candidate != nil {
		centeredText(canvas, r.style.ui, canvas.Bounds(), r.pairingText("Edição sugerida no app", "Suggested edition in the app", "Edición sugerida en la app"), 515, ink)
		centeredText(canvas, r.style.detail, canvas.Bounds(), ellipsis(r.style.detail, candidate.Title, right-margin), 580, ink)
		centeredText(canvas, r.style.detail, canvas.Bounds(), ellipsis(r.style.detail, candidate.Author, right-margin), 634, muted)
	}
	for i, line := range clippedLines(r.style.detail, detail, right-margin) {
		centeredText(canvas, r.style.detail, canvas.Bounds(), line, 755+i*55, ink)
	}
	if view.work == nil {
		// "Agora não" fecha o convite e segue para a leitura sem bloquear.
		label := r.labels.resumeTitle
		if view.entry.savedPage < 0 {
			label = r.labels.start
		}
		if !r.bookLinkKnown(view) && view.notice == "" && (view.suggestion.Status == "" || view.suggestion.Status == "sugerido") {
			label = r.bookLinkSkipLabel()
		}
		shade := lightButtons.paintPrimary(canvas, bookLinkRead, buttonReady)
		centeredText(canvas, r.style.action, bookLinkRead, label, centeredBaseline(r.style.action, bookLinkRead), shade)
		if r.bookLinkActionAvailable(view) {
			label := r.bookLinkCaption()
			if view.suggestion.Status == "sugerido" {
				label = r.pairingText("Confirmar vínculo", "Confirm link", "Confirmar vínculo")
			}
			centeredButton(canvas, r.style.ui, bookLinkAction, label, false)
		}
	}
	centeredButton(canvas, r.style.ui, footerArea, r.pairingText("Voltar", "Back", "Volver"), false)
	return canvas
}

func (r *reader) touchBookLink(ctx context.Context, point image.Point) error {
	view := r.bookLink
	if point.In(footerArea) {
		if view.cancel != nil {
			view.cancel()
		}
		r.bookLink = nil
		return r.show(ctx, false)
	}
	if view.work != nil {
		return nil
	}
	switch {
	case point.In(bookLinkRead):
		r.bookLink = nil
		for i, entry := range r.shelf.books {
			if entry.path == view.entry.path {
				return r.openShelfBook(ctx, i)
			}
		}
		return r.show(ctx, false)
	case point.In(bookLinkAction) && r.bookLinkActionAvailable(view):
		return r.requestBookLink(ctx, view.suggestion.Status == "sugerido")
	}
	return nil
}
