package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	pairingCheckInterval = 8 * time.Second
	pairingRetryInterval = 30 * time.Second
)

var (
	pairVerify = image.Rect(margin, 1010, right, 1130)
	pairBack   = image.Rect(margin, 1154, right, 1274)
)

type pairingForm struct {
	request   pairingRequest
	expires   time.Time
	nextCheck time.Time
	expired   bool
	name      string
}

type readerPairResult struct {
	request  pairingRequest
	expires  time.Time
	name     string
	exchange pairingExchange
	err      error
}

func (r *reader) pairingText(pt, en, es string) string { return shelfText(r.labels, pt, en, es) }

func pairingStepOneText(words func(pt, en, es string) string) string {
	return words(
		"No app FlipKin, em Ajustes > Dispositivos FlipKin, toque em Parear dispositivos (ou em Gerenciar dispositivos > Parear outro dispositivo).",
		"In the FlipKin app, go to Settings > FlipKin Devices and tap Pair devices (or Manage devices > Pair another device).",
		"En la app FlipKin, ve a Ajustes > Dispositivos FlipKin y toca Emparejar dispositivos (o Gestionar dispositivos > Emparejar otro dispositivo).",
	)
}

func (r *reader) pairCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	words := r.pairingText
	style := r.style
	paintSettingsHeader(canvas, style, words("Parear com o app", "Pair with app", "Emparejar con la app"))
	paintPairStep(canvas, style, 1, 224, pairingStepOneText(words), false)
	form := r.pairing
	hasCode := len(form.request.Code) == 8 && !form.expired
	paintPairStep(canvas, style, 2, 388, words("Digite este código no app:", "Enter this code in the app:", "Introduce este código en la app:"), !hasCode)
	for i := range 8 {
		x := 116 + i*124
		if i >= 4 {
			x += 64
		}
		area := image.Rect(x, 484, x+112, 636)
		border, weight := rule, 3
		if hasCode {
			border, weight = ink, 4
		}
		rect(canvas, area, border)
		rect(canvas, area.Inset(weight), white)
		if hasCode {
			centeredText(canvas, style.title, area, form.request.Code[i:i+1], centeredBaseline(style.title, area), ink)
		} else {
			rect(canvas, image.Rect(x+36, 556, x+76, 564), rule)
		}
	}
	separator := rule
	if hasCode {
		separator = ink
	}
	rect(canvas, image.Rect(614, 556, 658, 564), separator)

	label := words("Gerar código", "Generate code", "Generar código")
	if form.expired {
		stamp := form.expires.Format("15:04")
		message := fmt.Sprintf(words("Este código expirou às %s.", "This code expired at %s.", "Este código caducó a las %s."), stamp)
		write(canvas, style.ui, margin+76, 695, message, ink)
		write(canvas, style.settingsDetail, margin+76, 740, words("Gere um novo código e digite-o no app.", "Generate a new code and enter it in the app.", "Genera un código nuevo e introdúcelo en la app."), muted)
		label = words("Gerar novo código", "Generate new code", "Generar código nuevo")
	} else if hasCode {
		validUntil := fmt.Sprintf(words("Válido até %s", "Valid until %s", "Válido hasta las %s"), form.expires.Format("15:04"))
		paintControlIcon(canvas, image.Rect(404, 660, 448, 704), iconClock, ink)
		write(canvas, style.ui, 460, 698, validUntil, ink)
		card := image.Rect(margin, 748, right, 864)
		roundedAction(canvas, card, 8, rule)
		roundedAction(canvas, card.Inset(2), 6, white)
		paintControlIcon(canvas, image.Rect(88, 778, 144, 834), iconVersion, ink)
		write(canvas, style.settingsDetail, 164, 790, words("Este aparelho aparece no app como", "This device shows up in the app as", "Este dispositivo aparece en la app como"), muted)
		write(canvas, style.ui, 164, 834, ellipsis(style.ui, form.name, right-188), ink)
		paintPairStep(canvas, style, 3, 904, words("Confirme no app. O Reader conclui o pareamento automaticamente.", "Confirm in the app. The Reader will finish pairing automatically.", "Confirma en la app. El Reader completará el emparejamiento automáticamente."), false)
		waiting := words("Aguardando confirmação no app", "Waiting for confirmation in the app", "Esperando confirmación en la app")
		centeredText(canvas, style.ui, pairVerify, waiting, centeredBaseline(style.ui, pairVerify), muted)
	}
	if !hasCode {
		if r.pairingWork != nil {
			label = words("Gerando código…", "Generating code…", "Generando código…")
			shade := lightButtons.paintPrimary(canvas, pairVerify, buttonDisabled)
			centeredText(canvas, style.action, pairVerify, label, centeredBaseline(style.action, pairVerify), shade)
		} else {
			primaryButtonState(canvas, style.action, pairVerify, label, r.onlineActionState(pressed == pairVerify))
		}
	}
	centeredButton(canvas, style.action, pairBack, r.labels.cancel, pressed == pairBack)
	paintSettingsText(canvas, style, r.settingsNotice, margin, 1340, right-margin)
	return canvas
}

func paintPairStep(canvas *image.Gray, style *typography, number, y int, text string, mutedStep bool) {
	box := image.Rect(margin, y, margin+72, y+72)
	border, shade := ink, ink
	if mutedStep {
		border, shade = rule, muted
	}
	rect(canvas, box, border)
	rect(canvas, box.Inset(3), white)
	centeredText(canvas, style.ui, box, fmt.Sprint(number), centeredBaseline(style.ui, box), shade)
	for i, row := range wrap(style.detail, text, 1030) {
		write(canvas, style.detail, margin+100, y+30+i*48, row.text, shade)
	}
}

func (r *reader) pairingDeadline() time.Time {
	if r.settings == settingsPairing && !r.pairing.expired && r.pairing.request.Code != "" {
		return r.pairing.expires
	}
	return time.Time{}
}

func (r *reader) pairingWakeAt(visible bool) time.Time {
	deadline := r.pairingDeadline()
	if visible && r.pairingWork == nil && !r.pairing.nextCheck.IsZero() && r.pairing.nextCheck.Before(deadline) {
		return r.pairing.nextCheck
	}
	return deadline
}

func (r *reader) tickReaderPairing(ctx context.Context, now time.Time, visible bool) error {
	deadline := r.pairingDeadline()
	if deadline.IsZero() || !now.Before(deadline) {
		return r.expirePairing(ctx, now, visible)
	}
	if !visible || r.pairingWork != nil || r.pairing.nextCheck.IsZero() || now.Before(r.pairing.nextCheck) {
		return nil
	}
	r.pairing.nextCheck = now.Add(pairingCheckInterval)
	return r.requestReaderPairing(ctx, true)
}

func (r *reader) expirePairing(ctx context.Context, now time.Time, redraw bool) error {
	if deadline := r.pairingDeadline(); deadline.IsZero() || now.Before(deadline) {
		return nil
	}
	r.pairing.expired = true
	r.pairing.request = pairingRequest{}
	r.settingsNotice = ""
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}

func pairingDeviceName(device pairedDevice) string {
	return readerDeviceName(strings.TrimSpace(device.Name))
}

func (r *reader) needsPairing() bool {
	return r.integrationSync != nil && r.integrationSync.device.Token == ""
}

func (r *reader) startReaderPairing(ctx context.Context) error {
	if r.hasPendingWipe() {
		r.wipeIncomplete = true
		r.settingsNotice = r.wipeIncompleteNoticeText()
		return r.show(ctx, false)
	}
	r.cancelQuickProbe()
	r.pairingBack = r.settings
	r.settings = settingsPairing
	r.pairing = pairingForm{}
	return r.requestReaderPairing(ctx, false)
}

func (r *reader) requestReaderPairing(ctx context.Context, verify bool) error {
	if r.pairingWork != nil || !r.needsPairing() {
		return nil
	}
	form := r.pairing
	if verify && !time.Now().Before(form.expires) {
		return r.expirePairing(ctx, time.Now(), true)
	}
	if notice := r.onlineBlock(); notice != "" {
		if r.settingsNotice == notice {
			return nil
		}
		r.settingsNotice = notice
		return r.show(ctx, false)
	}
	api := r.integrationSync.api
	id := r.integrationSync.device.DeviceID
	name := pairingDeviceName(r.integrationSync.device)
	background, cancel := context.WithCancel(ctx)
	results := make(chan readerPairResult, 1)
	r.pairingWork, r.pairingCancel = results, cancel
	if !verify {
		r.settingsNotice = ""
		if err := r.show(ctx, false); err != nil {
			r.cancelReaderPairing()
			return err
		}
	}
	network, labels := r.quickSnapshot().network, r.labels
	_, native := r.panel.(regionDisplay)
	go func() {
		var result readerPairResult
		if native {
			if err := network.verifyWiFi(background, labels); err != nil {
				results <- readerPairResult{err: err}
				return
			}
		}
		if verify {
			result.exchange, result.err = api.exchangePairing(background, id, form.request.WaitSecret)
		} else {
			started := time.Now()
			result.name = name
			result.request, result.err = api.startPairing(background, id, name)
			if result.err == nil {
				result.expires = started.Add(result.request.Expires.Sub(result.request.ServerTime))
			}
		}
		results <- result
	}()
	return nil
}

func (r *reader) cancelReaderPairing() {
	if r.pairingCancel != nil {
		r.pairingCancel()
	}
	r.pairingWork, r.pairingCancel = nil, nil
	r.pairing = pairingForm{}
}

func (r *reader) touchReaderPairing(ctx context.Context, point image.Point) error {
	if point.In(pairBack) {
		r.cancelReaderPairing()
		r.settings, r.settingsNotice = r.pairingBack, ""
		return r.show(ctx, false)
	}
	if point.In(pairVerify) && r.pairingWork == nil && r.pairing.request.Code == "" && r.onlineBlock() == "" {
		if err := r.confirmSetting(ctx, pairVerify); err != nil {
			return err
		}
		return r.requestReaderPairing(ctx, false)
	}
	return nil
}

func (r *reader) completeReaderPairing(ctx context.Context, result readerPairResult, redraw bool) error {
	if r.pairingCancel != nil {
		r.pairingCancel()
	}
	r.pairingWork, r.pairingCancel = nil, nil
	if r.settings != settingsPairing {
		return nil
	}
	if r.pairing.expired && result.exchange.Status != "pareado" && result.request.Code == "" {
		if redraw {
			return r.show(ctx, false)
		}
		return nil
	}
	words := r.pairingText
	previousNotice := r.settingsNotice
	r.settingsNotice = ""
	switch {
	case errors.Is(result.err, errUpdateReader):
		return r.showUpdate(ctx, redraw)
	case result.err != nil:
		stage := "gerar código"
		checking := r.pairing.request.Code != ""
		if checking {
			stage = "verificar conexão"
		}
		r.recordProof("pareamento do FlipKin Reader (%s): falha", stage)
		var status deviceHTTPError
		if errors.As(result.err, &status) {
			r.settingsNotice = fmt.Sprintf(words("O servidor do FlipKin respondeu com erro %d. Tente de novo.", "The FlipKin server returned error %d. Try again.", "El servidor de FlipKin devolvió el error %d. Inténtalo de nuevo."), status)
		} else {
			r.settingsNotice = words("Não foi possível concluir a comunicação com o FlipKin. Verifique o Wi-Fi e tente de novo.", "Could not complete the connection to FlipKin. Check Wi-Fi and try again.", "No se pudo completar la conexión con FlipKin. Comprueba el Wi-Fi e inténtalo de nuevo.")
		}
		if checking {
			if status != 0 {
				r.settingsNotice = fmt.Sprintf(words("O FlipKin respondeu com erro %d. O Reader vai tentar de novo.", "FlipKin returned error %d. The Reader will try again.", "FlipKin devolvió el error %d. El Reader volverá a intentarlo."), status)
			} else {
				r.settingsNotice = words("Verifique o Wi-Fi. O Reader vai tentar de novo.", "Check Wi-Fi. The Reader will try again.", "Comprueba el Wi-Fi. El Reader volverá a intentarlo.")
			}
			delay := pairingRetryInterval
			if status == 429 {
				delay = time.Minute
			}
			r.pairing.nextCheck = time.Now().Add(delay)
			if r.settingsNotice == previousNotice {
				return nil
			}
		}
	case result.request.Code != "":
		r.recordProof("pareamento do FlipKin Reader: pedido recebido")
		r.pairing = pairingForm{request: result.request, expires: result.expires, nextCheck: time.Now().Add(pairingCheckInterval), name: result.name}
	case result.exchange.Status == "pareado":
		if err := r.installReaderPairing(result.exchange); err != nil {
			r.pairing = pairingForm{}
			if errors.Is(err, errPendingWipeBlocksPairing) {
				r.cancelReaderPairing()
				r.settings = r.pairingBack
				r.wipeIncomplete = true
				r.settingsNotice = r.wipeIncompleteNoticeText()
			} else {
				r.settingsNotice = words("Não foi possível salvar a conexão.", "Could not save the connection.", "No se pudo guardar la conexión.")
			}
		} else {
			r.cancelReaderPairing()
			r.settings = r.pairingBack
			r.refreshAccountQueue()
			r.startAccountProfile(ctx)
			r.settingsNotice = words("Aparelho pareado. Toque em Sincronizar.", "Device paired. Tap Sync.", "Dispositivo emparejado. Toca Sincronizar.")
		}
	case result.exchange.Status == "aguardando":
		r.pairing.nextCheck = time.Now().Add(pairingCheckInterval)
		if previousNotice == "" {
			return nil
		}
	case result.exchange.Status == "bloqueado":
		r.pairing = pairingForm{}
		r.settingsNotice = fmt.Sprintf(words("Tente novamente em %d segundos.", "Try again in %d seconds.", "Vuelve a intentarlo en %d segundos."), result.exchange.RetryAfter)
	case result.exchange.Status == "expirado" && !r.pairing.expires.IsZero():
		r.pairing.expired, r.pairing.request = true, pairingRequest{}
	default:
		r.recordProof("pareamento do FlipKin Reader: API não confirmou um pedido ativo")
		r.pairing = pairingForm{}
		r.settingsNotice = words("O código expirou ou já foi usado. Gere outro.", "The code expired or was used. Generate a new one.", "El código expiró o ya se usó. Genera uno nuevo.")
	}
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}

const annotationAdoptionFilename = "adocao-anotacoes.json"

type annotationAdoptionState struct {
	FirstPairingDone bool   `json:"primeiro_pareamento_concluido"`
	PendingAccount   string `json:"conta_pendente,omitempty"`
}

func annotationAdoptionPath(statePath string) string {
	if statePath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(statePath), annotationAdoptionFilename)
}

func loadAnnotationAdoptionState(statePath string) (annotationAdoptionState, error) {
	path := annotationAdoptionPath(statePath)
	if path == "" {
		return annotationAdoptionState{}, nil
	}
	raw, err := readIntegrationFile(path, migrationStateLimit)
	if errors.Is(err, os.ErrNotExist) {
		return annotationAdoptionState{}, nil
	}
	if err != nil {
		return annotationAdoptionState{}, err
	}
	var st annotationAdoptionState
	if err := json.Unmarshal(raw, &st); err != nil {
		return annotationAdoptionState{}, err
	}
	return st, nil
}

func storeAnnotationAdoptionState(statePath string, st annotationAdoptionState) error {
	path := annotationAdoptionPath(statePath)
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return writeAtomic(dir, path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(st)
	})
}

// commitPairing é o único caminho que grava o token de um pareamento novo, pela
// interface ou pela CLI. Com limpeza pendente, recusa antes de qualquer efeito:
// o token novo faria a retomada descartar o marcador sem apagar os dados
// antigos. O chamador mantém o bloqueio do diretório.
func commitPairing(dataDir, statePath string, device pairedDevice, prepare func() error) error {
	if hasPendingWipeMarker(dataDir, statePath) {
		return errPendingWipeBlocksPairing
	}
	if prepare != nil {
		if err := prepare(); err != nil {
			return err
		}
	}
	return storePairedDevice(statePath, device)
}

func (r *reader) installReaderPairing(result pairingExchange) error {
	client := r.integrationSync
	unlock, err := lockOfflineQueue(filepath.Dir(client.statePath))
	if err != nil {
		return err
	}
	defer unlock()
	current, err := loadPairedDevice(client.statePath)
	if err != nil {
		return err
	}
	if current.DeviceID != client.device.DeviceID || strings.TrimSpace(current.Token) != "" {
		return errors.New("pareamento local mudou")
	}
	adoptState, err := loadAnnotationAdoptionState(client.statePath)
	if err != nil {
		return err
	}
	clock := current.deviceClock
	current = result.pairedDevice(current.DeviceID, pairingDeviceName(current))
	current.deviceClock = clock
	if err := commitPairing(r.data, client.statePath, current, func() error {
		if !adoptState.FirstPairingDone {
			adoptState = annotationAdoptionState{
				FirstPairingDone: true,
				PendingAccount:   current.Account,
			}
			if err := storeAnnotationAdoptionState(client.statePath, adoptState); err != nil {
				return err
			}
		}
		return r.clearAutoSync()
	}); err != nil {
		return err
	}
	dir := filepath.Dir(client.statePath)
	if err := adoptProgressQueue(dir, current.Account, current.DeviceID); err != nil {
		log.Printf("adotar fila após pareamento do FlipKin Reader: %v", err)
	}
	client.dataDir = r.data
	client.device = current
	client.quotaUntil = time.Time{}
	client.queue.filename = progressQueuePath(dir, current.Account, current.DeviceID)
	client.queue.account = current.Account
	if adoptState.PendingAccount == current.Account {
		if err := r.adoptLocalAnnotations(current.Account); err != nil {
			client.annotationAdoptionPending = true
			log.Printf("adotar anotações locais após pareamento do FlipKin Reader: %v", err)
		} else {
			adoptState.PendingAccount = ""
			if err := storeAnnotationAdoptionState(client.statePath, adoptState); err == nil {
				client.annotationAdoptionPending = false
			} else {
				client.annotationAdoptionPending = true
			}
		}
	} else {
		client.annotationAdoptionPending = false
		r.reloadOpenBookAnnotations()
	}
	return nil
}

func adoptOwnerlessAnnotationsInDir(data, account string) error {
	if data == "" || !deviceAccount.MatchString(account) {
		return nil
	}
	return errors.Join(
		adoptOwnerlessHighlights(data, account),
		adoptOwnerlessNotes(data, account),
	)
}

func (r *reader) ensurePairedAnnotationsAdopted() {
	if r.data == "" || r.integrationSync == nil {
		return
	}
	r.integrationSync.dataDir = r.data
	r.integrationSync.retryPendingAnnotationAdoption(r.data)
	r.reloadOpenBookAnnotations()
}

func (r *reader) retryPairedAnnotationAdoption() {
	if r.data == "" || r.integrationSync == nil {
		return
	}
	device := r.accountDevice()
	if !r.integrationSync.annotationAdoptionPending && device.Token == "" {
		return
	}
	r.ensurePairedAnnotationsAdopted()
}

func (r *reader) reloadOpenBookAnnotations() {
	if r.book == nil || r.data == "" {
		return
	}
	if highlights, loadErr := loadHighlights(r.data, r.book); loadErr == nil {
		r.highlights = highlights
	}
	if notes, loadErr := loadReadingNotes(r.data, r.book); loadErr == nil {
		r.notes = notes
	}
	if r.settings == settingsNotebook {
		r.loadNotebook(r.annotationViewerAccount())
	}
}

func (r *reader) adoptLocalAnnotations(account string) error {
	if r.data == "" || !deviceAccount.MatchString(account) {
		return nil
	}
	err := adoptOwnerlessAnnotationsInDir(r.data, account)
	if r.integrationSync != nil {
		r.integrationSync.dataDir = r.data
		r.integrationSync.annotationAdoptionPending = err != nil
	}
	r.reloadOpenBookAnnotations()
	return err
}

func quarantineUnreadableAnnotationFile(path string) error {
	target := path + ".corrompido"
	if _, err := os.Lstat(target); err == nil {
		target = fmt.Sprintf("%s.%d.corrompido", path, time.Now().UnixNano())
	}
	return os.Rename(path, target)
}

func adoptOwnerlessHighlights(data, account string) error {
	dir := filepath.Join(data, "grifos")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, "._") || filepath.Ext(name) != ".json" || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		path := filepath.Join(dir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var highlights []readingHighlight
		if err := json.Unmarshal(raw, &highlights); err != nil {
			log.Printf("isolar grifos ilegíveis %s: %v", name, err)
			if qErr := quarantineUnreadableAnnotationFile(path); qErr != nil {
				errs = append(errs, fmt.Errorf("isolar grifos %s: %w", name, qErr))
			}
			continue
		}
		changed := false
		var adopted []readingHighlight
		for _, h := range highlights {
			if h.Account == "" {
				changed = true
				h.Account = account
				if slices.ContainsFunc(adopted, func(existing readingHighlight) bool {
					return existing.Account == account && existing.sameRange(h)
				}) {
					continue
				}
			}
			adopted = append(adopted, h)
		}
		if !changed {
			continue
		}
		if err := writeAtomic(dir, path, func(file *os.File) error {
			return json.NewEncoder(file).Encode(adopted)
		}); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func adoptOwnerlessNotes(data, account string) error {
	dir := filepath.Join(data, "notas")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, "._") || filepath.Ext(name) != ".json" || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		path := filepath.Join(dir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var notes []readingNote
		if err := json.Unmarshal(raw, &notes); err != nil {
			log.Printf("isolar notas ilegíveis %s: %v", name, err)
			if qErr := quarantineUnreadableAnnotationFile(path); qErr != nil {
				errs = append(errs, fmt.Errorf("isolar notas %s: %w", name, qErr))
			}
			continue
		}
		changed := false
		for i := range notes {
			if notes[i].Range.Account != "" {
				notes[i].Range.Account = ""
				changed = true
			}
			if notes[i].ownerAccount() == "" {
				notes[i].Account = account
				changed = true
			}
		}
		if !changed {
			continue
		}
		if err := writeAtomic(dir, path, func(file *os.File) error {
			return json.NewEncoder(file).Encode(notes)
		}); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
