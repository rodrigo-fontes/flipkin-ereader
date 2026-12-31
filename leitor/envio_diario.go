package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"net/http"
	"slices"
	"strings"
	"time"
)

type journalPostcardShare struct {
	Account string
	ID      string
	Day     string
}

func newJournalPostcardShare(account string, date time.Time) journalPostcardShare {
	var id [16]byte
	rand.Read(id[:])
	return journalPostcardShare{account, hex.EncodeToString(id[:]), date.Format(time.DateOnly)}
}

type journalPostcardSummary struct {
	ID  string `json:"id"`
	Day string `json:"dia"`
}

type journalSummary struct {
	Year      int                      `json:"ano"`
	Months    [12]int                  `json:"meses"`
	Books     int                      `json:"livros"`
	Postcards []journalPostcardSummary `json:"postais"`
	Consent   bool                     `json:"aceite"`
}

func (j *readingJournal) summary(account string) journalSummary {
	summary := journalSummary{Year: j.year, Postcards: []journalPostcardSummary{}, Consent: true}
	for day, owner := range j.data.DayAccounts {
		date, err := time.Parse(time.DateOnly, day)
		if owner == account && j.data.Days[day] && err == nil && date.Year() == j.year {
			summary.Months[date.Month()-1]++
		}
	}
	for book, owner := range j.data.BookAccounts {
		if owner == account && j.data.Completed[book] == j.year {
			summary.Books++
		}
	}
	for _, postcard := range j.data.Postcards {
		share := j.data.PostcardShares[postcard.UTC().Format(time.RFC3339Nano)]
		if share.Account == account && strings.HasPrefix(share.Day, fmt.Sprintf("%04d-", j.year)) {
			summary.Postcards = append(summary.Postcards, journalPostcardSummary{share.ID, share.Day})
		}
	}
	slices.SortFunc(summary.Postcards, func(a, b journalPostcardSummary) int {
		return strings.Compare(a.ID, b.ID)
	})
	return summary
}

func (s journalSummary) empty() bool {
	return s.Months == [12]int{} && s.Books == 0 && len(s.Postcards) == 0
}

var (
	journalShareEntry = image.Rect(margin, 1425, right, 1495)
	journalShareOptIn = image.Rect(margin, 785, right, 905)
	journalShareSend  = image.Rect(margin, 1000, right, 1120)
	errJournalOffline = errors.New("Wi-Fi indisponível")
)

func journalPairing(device pairedDevice) string {
	digest := sha256.Sum256([]byte(device.Token))
	return hex.EncodeToString(digest[:])
}

func (r *reader) journalShareAccount() string {
	if !readerFeatureJournalShare {
		return ""
	}
	device, j := r.accountDevice(), &r.readingJournal
	if device.Token != "" && deviceAccount.MatchString(device.Account) && device.Account == j.data.ShareAccount &&
		journalPairing(device) == j.data.SharePairing {
		return device.Account
	}
	return ""
}

func (r *reader) journalShareBlock() string {
	text := r.pairingText
	switch {
	case r.updateRequired:
		return r.updateMessage()
	case r.integrationSync == nil || r.integrationSync.api == nil:
		return text("Serviço indisponível.", "Service unavailable.", "Servicio no disponible.")
	case r.accountDevice().Token == "" || !deviceAccount.MatchString(r.accountDevice().Account):
		return text("Pareie o Reader com o app FlipKin.", "Pair Reader with the FlipKin app.", "Vincula el Reader con la app FlipKin.")
	default:
		return r.onlineBlock()
	}
}

func (r *reader) journalShareCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style := blank(), r.listTypography()
	j, text := &r.readingJournal, r.pairingText
	paintSettingsHeader(canvas, style, text("Envio privado ao app", "Private sync to the app", "Envío privado a la app"))
	copy := text(
		"Envie ao FlipKin as datas e os IDs dos postais e os totais de dias e livros concluídos. A cópia aparece na Retrospectiva da sua conta. O envio é manual e inclui apenas os registros feitos para esta conta após a ativação.",
		"Send postcard dates and IDs, reading days and book totals to FlipKin. Find the copy in your account’s Year in Review. Send it manually, including only records made for this account after you enable it.",
		"Envía a FlipKin las fechas y los identificadores de los postales y los totales de días y libros terminados. La copia aparece en la Retrospectiva de tu cuenta. El envío es manual e incluye solo los registros de esta cuenta tras activarlo.",
	)
	for i, row := range wrap(style.detail, copy, right-margin) {
		write(canvas, style.detail, margin, 314+i*55, row.text, ink)
	}
	notice := j.shareNotice
	account := r.journalShareAccount()
	block := r.journalShareBlock()
	optIn := text("Ativar envio", "Enable sync", "Activar envío")
	if account != "" {
		optIn = text("Desativar envio", "Turn sync off", "Desactivar envío")
	}
	paintJournalButton(canvas, style, journalShareOptIn, optIn, (block == "" || account != "") && j.shareWork == nil, pressed)
	if account != "" {
		label := fmt.Sprintf(text("Enviar %d ao app", "Send %d to the app", "Enviar %d a la app"), j.year)
		hasSummary := !j.summary(account).empty()
		paintJournalButton(canvas, style, journalShareSend, label, block == "" && hasSummary && j.shareWork == nil, pressed)
		if block == "" && !hasSummary && notice == "" {
			notice = text("Ainda não há registros para enviar neste ano.", "There are no records to send for this year yet.", "Aún no hay registros para enviar de este año.")
		}
	}
	if block != "" {
		notice = block
	}
	if j.shareWork != nil {
		notice = text("Enviando…", "Sending…", "Enviando…")
	}
	for i, row := range wrap(style.settingsDetail, notice, right-margin) {
		write(canvas, style.settingsDetail, margin, 1190+i*42, row.text, ink)
	}
	footer(canvas, style, text("Voltar", "Back", "Volver"), pressed == footerArea)
	return canvas
}

func paintJournalButton(canvas *image.Gray, style *typography, area image.Rectangle, label string, enabled bool, pressed image.Rectangle) {
	if enabled {
		centeredButton(canvas, style.ui, area, label, pressed == area)
		return
	}
	shade := lightButtons.paint(canvas, area, buttonDisabled)
	centeredText(canvas, style.ui, area, label, centeredBaseline(style.ui, area), shade)
}

func (r *reader) touchJournalShare(ctx context.Context, point image.Point) error {
	j := &r.readingJournal
	if !readerFeatureJournalShare {
		j.cancelShare()
		j.sharing = false
		return nil
	}
	account := r.journalShareAccount()
	switch {
	case point.In(footerArea):
		j.cancelShare()
		j.sharing = false
	case point.In(journalShareOptIn) && j.shareWork == nil:
		if account == "" && r.journalShareBlock() != "" {
			return nil
		}
		oldAccount, oldPairing := j.data.ShareAccount, j.data.SharePairing
		if account != "" {
			j.data.ShareAccount, j.data.SharePairing = "", ""
		} else {
			device := r.accountDevice()
			j.data.ShareAccount, j.data.SharePairing = device.Account, journalPairing(device)
		}
		j.shareNotice = ""
		if j.save(r.data) != nil {
			j.data.ShareAccount, j.data.SharePairing = oldAccount, oldPairing
			j.shareNotice = r.pairingText("Não foi possível guardar sua escolha.", "Couldn't save your choice.", "No se pudo guardar tu elección.")
		} else if account != "" {
			j.shareNotice = r.pairingText("O envio foi desativado. A cópia já enviada continua no app.", "Sync is off. The existing copy stays in the app.", "El envío se desactivó. La copia enviada sigue en la app.")
		}
	case point.In(journalShareSend) && account != "" && j.shareWork == nil && r.journalShareBlock() == "":
		return r.sendJournalSummary(ctx, j.summary(account))
	default:
		return nil
	}
	return r.show(ctx, false)
}

func (r *reader) sendJournalSummary(ctx context.Context, summary journalSummary) error {
	if !readerFeatureJournalShare || summary.empty() {
		return nil
	}
	j, sync := &r.readingJournal, r.integrationSync
	device, err := loadPairedDevice(sync.statePath)
	if err != nil || !device.samePairing(sync.device) || journalPairing(device) != j.data.SharePairing {
		return r.finishJournalShare(ctx, errDeviceStateChanged, true)
	}
	background, cancel := context.WithCancel(ctx)
	work := make(chan error, 1)
	j.shareCancel, j.shareWork = cancel, work
	if err := r.show(ctx, false); err != nil {
		j.cancelShare()
		return err
	}
	api, statePath, network, labels := sync.api, sync.statePath, *r.network, r.labels
	go func() {
		if err := network.verifyWiFi(background, labels); err != nil {
			work <- errJournalOffline
			return
		}
		paired, err := loadPairedDevice(statePath)
		if err != nil || !paired.samePairing(device) {
			work <- errDeviceStateChanged
			return
		}
		result := struct {
			OK bool `json:"ok"`
		}{}
		err = api.request(background, http.MethodPut, "leitura/diario", device.Token, summary, &result)
		if err == nil && !result.OK {
			err = errors.New("confirmação do diário ausente")
		}
		work <- err
	}()
	return nil
}

func (j *readingJournal) cancelShare() {
	if j.shareCancel != nil {
		j.shareCancel()
	}
	j.shareCancel, j.shareWork = nil, nil
}

func (r *reader) finishJournalShare(ctx context.Context, result error, redraw bool) error {
	j, text := &r.readingJournal, r.pairingText
	j.cancelShare()
	switch {
	case result == nil:
		j.shareNotice = text("Enviado. Abra a Retrospectiva no app FlipKin.", "Sent. Open Year in Review in the FlipKin app.", "Enviado. Abre la Retrospectiva en la app FlipKin.")
	case errors.Is(result, errJournalOffline):
		j.shareNotice = r.labels.controls.connectNeeded
	case errors.Is(result, errDeviceStateChanged), errors.Is(result, deviceHTTPError(http.StatusUnauthorized)):
		j.shareNotice = text("Confira o pareamento com o app.", "Check the pairing in the app.", "Comprueba la vinculación con la app.")
	case errors.Is(result, deviceHTTPError(http.StatusUpgradeRequired)):
		r.updateRequired = true
		j.shareNotice = r.updateMessage()
	default:
		j.shareNotice = text("Não foi possível enviar. Tente novamente.", "Couldn't send. Try again.", "No se pudo enviar. Inténtalo de nuevo.")
	}
	if redraw && r.settings == settingsReadingJournal && j.sharing {
		return r.show(ctx, false)
	}
	return nil
}
