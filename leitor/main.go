package main

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/image/font"
)

type reader struct {
	focus                readingFocus
	readingFooterView    readingFooterView
	book                 *book
	bookFace             font.Face
	bookStroke           int
	closeBookFace        func()
	readingOptions       readingOptions
	typographyWork       <-chan typographyResult
	typographyCancel     context.CancelFunc
	typographyDraft      *typographyDraft
	language             string
	viewAnchor           anchor
	jumpOrigin           *anchor
	notebook             []notebookEntry
	notebookScreen       int
	notebookAccount      string // conta para a qual r.notebook foi montado
	epubExtras           epubExtras
	readingReminder      readingReminder
	readingJournal       readingJournal
	libraryContent       libraryContentSearch
	vocabulary           vocabularyReview
	pdf                  pdfReading
	textTab              typographyTab
	fontSamples          []font.Face
	closeSamples         []func()
	deviceOptions        deviceOptions
	nightHint            bool
	nightWork            <-chan nightResult
	nightHintDay         int
	touchLocked          bool
	shelf                *shelf
	deferManualResume    bool
	pendingResume        *lastBook
	bookOpen             <-chan bookOpenResult
	bookLink             *bookLinkView
	retomada             retomadaLeituraEstado
	idleSleepCover       sleepCoverCache
	launchedAt           time.Time
	bookOpenCancel       context.CancelFunc
	shelfSearch          *string
	shelfOrganization    shelfOrganization
	searchKeyboard       keyboard
	shelfOpeningIndex    int
	bookPath             string
	data                 string
	pairingStatePath     string // conhecido mesmo se a integração não abrir
	style                *typography
	labels               words
	pages                []page
	position             string
	current              int
	saved                int
	reading              bool
	readingPending       bool
	readingAnchorPending bool
	deferPageSave        bool
	pageSaveDue          time.Time
	pageSaveWork         <-chan pageSaveResult
	positionRecovery     bool
	readingJump          jumpForm
	chaptersScreen       int
	foldsScreen          int
	folds                map[string][]anchor
	foldReadFailed       bool
	readingWarning       string
	highlights           []readingHighlight
	highlightDraft       highlightSelection
	notes                []readingNote
	noteForm             readingNoteForm
	dictionary           dictionaryView
	dictionaryWork       <-chan dictionaryResult
	dictionaryCancel     context.CancelFunc
	session              localReadingSession
	finishBook           bookFinish
	bookSearch           bookSearch
	bookSearchWork       <-chan bookSearchPage
	bookSearchCancel     context.CancelFunc
	automatic            bool
	notice               string
	proofLog             string
	diagnostics          []byte
	started              bool
	refreshes            int
	panel                display
	settings             settingsState
	settingsNotice       string
	syncFromQuick        bool
	pairing              pairingForm
	pairingWork          <-chan readerPairResult
	pairingCancel        context.CancelFunc
	pairingBack          settingsState
	accountProfileWork   <-chan accountProfileResult
	accountPending       int
	accountPendingKnown  bool
	accountDetailsBack   settingsState
	accountProfileCancel context.CancelFunc
	disconnectWork       <-chan accountDisconnectResult
	disconnectCancel     context.CancelFunc
	unpairWipeData       bool
	wipePending          wipePendingSummary
	wipeWork             <-chan accountWipeResult
	accountDataCleaned   bool
	wipeIncomplete       bool
	manualSync           <-chan manualSyncResult
	manualSyncCancel     context.CancelFunc
	manualSyncCancelled  bool
	updateRequired       bool
	manualSyncNotice     string
	wifiRadioBusy        bool
	wifiRadioAdjusting   networkRadio
	manualSyncBack       settingsState
	deferredRemoteMove   *deferredRemoteMove
	quickHandleUntil     time.Time
	quickHandleRedraw    bool
	readingQuickHint     bool
	quickProbe           <-chan quickDeviceSnapshot
	quickProbeCancel     context.CancelFunc
	wifiWork             <-chan wifiResult
	wifiCancel           context.CancelFunc
	wifiDisconnecting    bool
	wifiNetworks         []wifiNetwork
	wifiPage             int
	wifiJoin             *wifiJoinForm
	autoSync             bool
	lastSyncAt           time.Time
	bluetooth            *deviceBluetooth
	volume               *deviceVolume
	discoverBluetooth    func(context.Context) *deviceBluetooth
	deviceStorage        func() string
	batteryHealth        func() int
	deviceBatteryHealth  int
	batteryLevel         func(context.Context) int
	deviceStorageLabel   string
	lightWrites          lightUpdates
	deviceBattery        int
	lighting             *deviceLighting
	network              *deviceNetwork
	restartDevice        func(context.Context) error
	progressCapture      *progressCapture
	captureKey           string
	testSync             *testSync
	integrationSync      *integrationSync
}

type display interface {
	show(context.Context, *image.Gray, bool) error
}

type progressPreview struct {
	target              *readingProgress
	confirmationPending bool
	unknownBook         bool
}

type epubInfoOptions struct {
	preview      progressPreview
	consultation progressConsultation
	batchContext string
}

type pngDisplay string

func (display pngDisplay) show(_ context.Context, canvas *image.Gray, _ bool) error {
	return writeAtomic(filepath.Dir(string(display)), string(display), func(file *os.File) error {
		encoder := png.Encoder{CompressionLevel: png.BestSpeed}
		return encoder.Encode(file, canvas)
	})
}

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func automaticMarkerStatus(marker string) (available, enabled bool) {
	if _, err := os.Stat(marker); err == nil {
		return true, true
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, false
	}
	// O firmware desmonta a partição de livros enquanto ela está exposta por USB.
	_, err := os.Stat(filepath.Join(filepath.Dir(marker), "iniciar.sh"))
	return err == nil, false
}

func readingVolumeStatus(bootMarker, volumeMarker string) (available, enabled bool) {
	if volumeMarker != "" {
		if _, err := os.Stat(volumeMarker); err != nil {
			return false, false
		}
	}
	if bootMarker == "" {
		return true, true
	}
	return automaticMarkerStatus(bootMarker)
}

func run() error {
	launchedAt := time.Now()
	epub := flag.String("epub", "o-mapa-das-mares.epub", "EPUB local")
	library := flag.String("library", "", "diretório de EPUBs da estante")
	data := flag.String("data", "posicoes", "diretório de posições")
	info := flag.Bool("epub-info", false, "exibe metadados e progresso local do EPUB em JSON")
	sentBatch := flag.String("conferir-lote", "", "lê o JSON do lote de teste gerado anteriormente")
	batchResponse := flag.String("resposta-lote", "", "lê o JSON da resposta de teste correspondente")
	retryBatch := flag.Bool("prever-reenvio", false, "exibe os registros que o FlipKin Reader reenviaria após a conferência do lote")
	offlineQueue := flag.String("fila-offline", "", "arquivo separado da fila de progresso offline")
	queueAccount := flag.String("conta-fila", "", "conta de teste vinculada à fila offline")
	addBatch := flag.String("adicionar-lote", "", "acrescenta um lote de progresso à fila offline")
	captureProgress := flag.Bool("capturar-progresso", false, "registra a posição salva nos encerramentos da leitura")
	queueDevice := flag.String("aparelho-fila", "", "identificador de teste do aparelho para a captura de progresso")
	oasisIntegration := flag.Bool("integracao-oasis", false, "usa a integração privada e a API oficial no Oasis")
	deviceEndpoint := flag.String("api-aparelho", "", "URL HTTPS base da API do aparelho, incluindo a versão")
	pairingState := flag.String("estado-pareamento", "", "arquivo privado do estado de pareamento")
	pairingName := flag.String("nome-aparelho", readerProductName, "nome mostrado no app ao parear")
	testServer := flag.String("servidor-teste", "", "endereço HTTP local para habilitar Sincronizar")
	var diagnostic epubInfoOptions
	consultation := &diagnostic.consultation
	flag.StringVar(&consultation.filename, "consulta-progresso", "", "lê um JSON de teste da consulta do app (use com -epub-info)")
	flag.BoolVar(&consultation.requestOnly, "requisicao-progresso", false, "gera o JSON da requisição de consulta (use com -epub-info)")
	flag.BoolVar(&consultation.useMD5Key, "consulta-md5p", false, "usa a chave provisória do plugin na requisição ou na prévia da resposta")
	flag.StringVar(&diagnostic.batchContext, "lote-progresso", "", "gera um lote de progresso com um contexto JSON de teste (use com -epub-info)")
	proposed := &diagnostic.preview
	flag.Func("pos-bp", "projeta a página no FlipKin Reader para um progresso de 0 a 10000 (use com -epub-info)", func(value string) error {
		bp, err := strconv.Atoi(value)
		if err != nil || bp < 0 || bp > fullReadingProgress {
			return fmt.Errorf("informe um inteiro de 0 a %d", fullReadingProgress)
		}
		progress := readingProgress(bp)
		proposed.target = &progress
		return nil
	})
	flag.BoolVar(&proposed.confirmationPending, "confirmacao-pendente", false, "simula a confirmação de recuo pendente no app (use com -pos-bp)")
	lang := flag.String("lang", "pt", "pt, en ou es")
	preview := flag.String("preview", "", "simula a tela num PNG e recebe comandos pela entrada padrão")
	automatic := flag.Bool("automatic", false, "abre a última leitura e oculta a saída de desenvolvimento")
	launchLog := flag.String("launch-log", "", "registra os marcos da sessão automática")
	displayLease := flag.String("display-lease", "", "diretório temporário do controle de tela")
	bootMarker := flag.String("boot-marker", "", "arquivo que mantém a sessão automática ativa")
	volumeMarker := flag.String("volume-marker", "", "arquivo que indica que o volume de livros está disponível")
	orientationState := flag.String("orientation-state", "", "posição física verificada do Oasis")
	flag.Parse()
	if *oasisIntegration && (*library == "" || *deviceEndpoint != "" || *pairingState != "" || *info ||
		*captureProgress || *testServer != "" || *offlineQueue != "" || *queueAccount != "" ||
		*queueDevice != "" || *sentBatch != "" || *batchResponse != "") {
		return errors.New("use -integracao-oasis somente na leitura, sem substituir o endereço ou o estado")
	}
	var integration *integrationSync
	var capture *progressCapture
	if *oasisIntegration {
		log.SetOutput(io.Discard)
		legacy := filepath.Join(*data, "integracao")
		if err := migrateOasisIntegration(legacy, oasisIntegrationDir); err != nil {
			// A leitura continua disponível e não volta a gravar estado no USB.
			log.Printf("integração do aparelho indisponível: %v", err)
		} else if oasisDeviceAPI != "" {
			api, err := newDeviceAPI(oasisDeviceAPI)
			if err == nil {
				var configured *integrationSync
				configured, err = newIntegrationSyncWithData(api, filepath.Join(oasisIntegrationDir, integrationState), *data)
				if err == nil {
					integration, capture = configured, &configured.queue
				}
			}
			if err != nil {
				log.Printf("integração do aparelho indisponível: %v", err)
			}
		}
	}
	if *deviceEndpoint != "" || *pairingState != "" {
		if *info || *captureProgress || *testServer != "" || *offlineQueue != "" ||
			*queueAccount != "" || *queueDevice != "" || *sentBatch != "" || *batchResponse != "" {
			return errors.New("execute a integração separadamente dos diagnósticos e da fila de teste")
		}
		if *pairingState == "" {
			*pairingState = filepath.Join(*data, "integracao", "estado.json")
		}
		var api *deviceAPI
		var err error
		if *deviceEndpoint != "" {
			api, err = newDeviceAPI(*deviceEndpoint)
			if err != nil {
				return err
			}
		}
		if *library == "" {
			if api == nil {
				return errors.New("o pareamento requer -api-aparelho")
			}
			return pairDevice(context.Background(), api, *pairingState, *data, *pairingName, os.Stdin, os.Stdout)
		}
		configured, err := newIntegrationSyncWithData(api, *pairingState, *data)
		if err != nil {
			return err
		}
		capture = &configured.queue
		if api != nil {
			integration = configured
		}
	}
	if *testServer != "" && (!*captureProgress || *library == "") {
		return fmt.Errorf("-servidor-teste requer -capturar-progresso e -library")
	}
	if *captureProgress {
		if *offlineQueue == "" || strings.TrimSpace(*queueAccount) == "" || !validDeviceID(*queueDevice) {
			return fmt.Errorf("-capturar-progresso requer -fila-offline, -conta-fila e -aparelho-fila válido")
		}
		if *info || *addBatch != "" || *sentBatch != "" || *batchResponse != "" || *retryBatch ||
			diagnostic.batchContext != "" || consultation.filename != "" || consultation.requestOnly ||
			consultation.useMD5Key || proposed.target != nil || proposed.confirmationPending {
			return fmt.Errorf("use -capturar-progresso durante a leitura")
		}
		queue, _, err := loadOfflineQueue(*offlineQueue, *queueAccount)
		if err != nil {
			return err
		}
		if queue.Device != "" && queue.Device != *queueDevice {
			return fmt.Errorf("a fila offline pertence a outro aparelho")
		}
		capture = &progressCapture{filename: *offlineQueue, account: *queueAccount, device: *queueDevice}
	} else if *queueDevice != "" {
		return fmt.Errorf("-aparelho-fila requer -capturar-progresso")
	} else if *offlineQueue != "" || *queueAccount != "" || *addBatch != "" {
		if *info || *preview != "" || *library != "" || *automatic || *retryBatch ||
			diagnostic.batchContext != "" || consultation.filename != "" || consultation.requestOnly ||
			consultation.useMD5Key || proposed.target != nil || proposed.confirmationPending {
			return fmt.Errorf("execute a fila offline separadamente da leitura e das prévias")
		}
		return runOfflineQueue(os.Stdout, *offlineQueue, *queueAccount, *addBatch, *sentBatch, *batchResponse)
	}
	if *sentBatch != "" || *batchResponse != "" || *retryBatch {
		if *sentBatch == "" || *batchResponse == "" {
			return fmt.Errorf("use -conferir-lote e -resposta-lote juntos")
		}
		if *info || *preview != "" || *library != "" || *automatic ||
			diagnostic.batchContext != "" || consultation.filename != "" || consultation.requestOnly ||
			consultation.useMD5Key || proposed.target != nil || proposed.confirmationPending {
			return fmt.Errorf("execute a conferência do lote separadamente da leitura e da consulta de EPUB")
		}
		return writeBatchReview(os.Stdout, *sentBatch, *batchResponse, *retryBatch)
	}
	if diagnostic.batchContext != "" {
		if !*info {
			return fmt.Errorf("-lote-progresso requer -epub-info")
		}
		if consultation.filename != "" || consultation.requestOnly || consultation.useMD5Key ||
			proposed.target != nil || proposed.confirmationPending {
			return fmt.Errorf("use -lote-progresso separadamente das opções de consulta")
		}
	}
	if consultation.useMD5Key && consultation.filename == "" && !consultation.requestOnly {
		return fmt.Errorf("-consulta-md5p requer -consulta-progresso ou -requisicao-progresso")
	}
	if consultation.requestOnly {
		if !*info {
			return fmt.Errorf("-requisicao-progresso requer -epub-info")
		}
		if consultation.filename != "" || proposed.target != nil || proposed.confirmationPending {
			return fmt.Errorf("use -requisicao-progresso, -consulta-progresso ou -pos-bp separadamente")
		}
	}
	if consultation.filename != "" {
		if !*info {
			return fmt.Errorf("-consulta-progresso requer -epub-info")
		}
		if proposed.target != nil || proposed.confirmationPending {
			return fmt.Errorf("use -consulta-progresso ou os argumentos de progresso manual")
		}
	}
	if proposed.confirmationPending && proposed.target == nil {
		return fmt.Errorf("-confirmacao-pendente requer -pos-bp")
	}
	if proposed.target != nil && !*info {
		return fmt.Errorf("-pos-bp requer -epub-info")
	}

	if *library != "" && !*info && capture == nil && !*oasisIntegration {
		local, err := newIntegrationSyncWithData(nil, filepath.Join(*data, "integracao", "estado.json"), *data)
		if err != nil {
			log.Print("fila local do aparelho indisponível")
		} else {
			capture = &local.queue
		}
	}

	language := *lang
	labels, ok := translations[language]
	if !ok {
		return fmt.Errorf("idioma inválido: %s", *lang)
	}
	style, err := newTypography()
	if err != nil {
		return err
	}
	prefs := loadReaderPreferences(*data)
	explicitLanguage := false
	flag.Visit(func(f *flag.Flag) { explicitLanguage = explicitLanguage || f.Name == "lang" })
	if savedLabels, valid := translations[prefs.Language]; valid && !explicitLanguage && !*info {
		language, labels = prefs.Language, savedLabels
	}
	folds, foldErr := loadFolds(*data)
	app := reader{style: style, folds: folds, foldReadFailed: foldErr != nil, launchedAt: launchedAt, language: language, labels: labels, data: *data, session: localReadingSession{last: readSessionSummary(*data)}, saved: -1, automatic: *automatic, proofLog: *launchLog, progressCapture: capture, integrationSync: integration, pairingStatePath: readerPairingStatePath(*oasisIntegration, *pairingState, *data, *library), autoSync: prefs.AutoSync, deviceBattery: -1, deviceBatteryHealth: -1, deviceOptions: prefs.Device, readingQuickHint: !prefs.Device.QuickControlsOpened}
	app.syncAutoSyncState()
	if !*info {
		if err := app.resumePendingWipeOnStartup(); err != nil {
			log.Printf("retomar limpeza pendente na abertura: %v", err)
		}
		app.ensurePairedAnnotationsAdopted()
	}
	app.readingJournal.load(*data)
	if !*info {
		if err := app.applyReadingOptions(prefs.Reading); err != nil {
			log.Printf("tipografia salva: %v", err)
		}
		defer func() {
			if app.closeBookFace != nil {
				app.closeBookFace()
			}
			if app.typographyDraft != nil && app.typographyDraft.closeFace != nil {
				app.typographyDraft.closeFace()
			}
			for _, release := range app.closeSamples {
				release()
			}
		}()
	}

	if *testServer != "" {
		app.testSync, err = newTestSync(*testServer, *capture)
		if err != nil {
			return err
		}
	}
	if *info {
		return app.writeEPUBInfo(os.Stdout, *epub, diagnostic)
	}
	if *library != "" {
		app.shelf = &shelf{dir: filepath.Clean(*library), sample: filepath.Clean(*epub), data: *data, largeRows: prefs.Device.LargeInterface}
		app.deferManualResume = *preview == ""
		app.restoreLibrary()
	} else {
		if err := app.chooseBook(*epub); err != nil {
			return err
		}
		if app.automatic && app.saved >= 0 {
			app.current, app.reading = app.saved, true
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer stop()
	if *preview != "" {
		app.panel = pngDisplay(*preview)
		return app.simulate(ctx)
	}
	return runOasis(ctx, &app, *displayLease, *bootMarker, *volumeMarker, *orientationState)
}

func (r *reader) writeEPUBInfo(output io.Writer, filename string, options epubInfoOptions) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return err
	}
	archive, err := zip.NewReader(file, stat.Size())
	if err != nil {
		return err
	}
	volume, err := readBook(archive)
	if err != nil {
		return err
	}
	fileHash, err := hashEPUB(file)
	if err != nil {
		return err
	}
	legacyKey, err := legacyBookKey(file, stat.Size())
	if err != nil {
		return fmt.Errorf("calcular chave do plugin: %w", err)
	}
	// O SHA-256 continua sendo a chave padrão da consulta de teste.
	key := "sha256:" + fileHash
	consultation, proposed := options.consultation, options.preview
	if consultation.useMD5Key {
		key = legacyKey
	}
	if consultation.requestOnly {
		request := struct {
			Keys []string `json:"chaves"`
		}{Keys: []string{key}}
		return json.NewEncoder(output).Encode(request)
	}
	if consultation.filename != "" {
		data, err := os.ReadFile(consultation.filename)
		if err != nil {
			return fmt.Errorf("ler consulta de teste: %w", err)
		}
		proposed, err = progressPreviewFromJSON(data, key)
		if err != nil {
			return fmt.Errorf("consulta de teste: %w", err)
		}
	}
	position, positionErr := loadAnchor(filepath.Join(r.data, volume.key+".json"))
	var local readingProgress
	localValid := false
	if positionErr == nil {
		local, localValid = volume.progressForAnchor(position)
	}
	if options.batchContext != "" {
		if positionErr != nil {
			return fmt.Errorf("o lote de teste requer uma posição salva: %w", positionErr)
		}
		if !localValid {
			return fmt.Errorf("a posição salva não corresponde ao texto deste EPUB")
		}
		return writeProgressBatch(output, options.batchContext, key, local)
	}
	pages := buildPageMap(volume, r.style, r.style.book, defaultReadingOptions, false)
	evidence, err := readEPUBPaginationEvidence(archive, volume)
	if err != nil {
		return err
	}
	info := struct {
		Title          string                 `json:"titulo"`
		Author         string                 `json:"autor,omitempty"`
		ISBN           string                 `json:"isbn,omitempty"`
		Format         string                 `json:"formato"`
		FileSHA256     string                 `json:"sha256_arquivo"`
		LegacyBookKey  string                 `json:"chave_koreader_md5p"`
		Pages          int                    `json:"paginas_wing"`
		Pagination     epubPaginationEvidence `json:"paginacao_epub"`
		Progress       *readingProgress       `json:"progresso_local_bp,omitempty"`
		TargetPage     int                    `json:"pagina_alvo_wing,omitempty"`
		TargetProgress *readingProgress       `json:"progresso_alvo_bp,omitempty"`
		Action         string                 `json:"acao_progresso,omitempty"`
	}{
		Title: volume.title, Author: volume.author, ISBN: volume.isbn, Format: "epub",
		FileSHA256: fileHash, LegacyBookKey: legacyKey, Pages: len(pages), Pagination: evidence,
	}
	if localValid {
		info.Progress = &local
	} else if positionErr != nil && !errors.Is(positionErr, os.ErrNotExist) {
		log.Printf("retomada: %v", positionErr)
	}
	if proposed.unknownBook {
		info.Action = "livro_desconhecido"
	} else if proposed.target != nil {
		chapterIndex, anchor, effectiveProgress := volume.anchorForProgress(*proposed.target)
		info.TargetPage = findPageInChapter(pages, chapterIndex, anchor) + 1
		info.TargetProgress = &effectiveProgress
		localKnown := localValid || errors.Is(positionErr, os.ErrNotExist)
		info.Action = remoteProgressAction(local, effectiveProgress, localKnown, proposed.confirmationPending)
	}
	return json.NewEncoder(output).Encode(info)
}

func (r *reader) show(ctx context.Context, flash bool) error {
	r.applyDeferredRemoteMove()
	return r.present(ctx, r.screenCanvas(), flash)
}

const partialRefreshLimit = 5

func (r *reader) redrawArea(ctx context.Context, area image.Rectangle) error {
	if panel, ok := r.panel.(regionDisplay); ok && r.refreshes < partialRefreshLimit {
		canvas := r.screenCanvas().SubImage(area).(*image.Gray)
		return r.presentRegion(ctx, panel, canvas, area)
	}
	return r.show(ctx, false)
}

func (r *reader) presentRegion(ctx context.Context, panel regionDisplay, canvas *image.Gray, area image.Rectangle) error {
	frame := r.displayFrame(canvas)
	if r.onLandscapePage() {
		area = frame.Bounds()
	}
	if err := panel.showRegion(ctx, frame, area); err != nil {
		return err
	}
	r.refreshes++
	return nil
}

func (r *reader) screenCanvas() *image.Gray {
	if r.settings != settingsClosed && r.settings != settingsQuickPending {
		return r.settingsCanvas(image.Rectangle{})
	}
	return r.baseCanvas()
}

func (r *reader) baseCanvas() *image.Gray {
	if r.retomada.ativa && r.settings == settingsClosed {
		return r.retomadaLeituraCanvas()
	}
	if r.bookLink != nil {
		return r.bookLinkCanvas()
	}
	if r.reading {
		return r.readingCanvas(false)
	}
	if r.shelf != nil {
		if r.bookOpen != nil {
			return r.shelfCanvas(shelfOpening)
		}
		return r.shelfCanvas(shelfReady)
	}
	return r.homeCanvas(homeReady)
}

func (r *reader) readingDestination() string {
	if r.shelf == nil {
		return r.labels.home
	}
	if selected := r.shelf.selected; r.bookPath != "" && selected >= 0 &&
		selected < len(r.shelf.books) && r.shelf.books[selected].path == r.bookPath {
		return r.labels.home
	}
	return r.labels.library
}

func (r *reader) readingCanvas(pressed bool) *image.Gray {
	return r.readingCanvasBelow(pressed, 0)
}

func (r *reader) readingCanvasBelow(pressed bool, y int) *image.Gray {
	labels := r.labels
	labels.home = r.readingDestination()
	canvas := paintPage(r.style, labels, r.book, r.pages, r.current, pressed, r.layoutFace(), r.readingOptions.normalized(), r.bookStroke, r.activeAnchor(), y, r.touchLocked, r.readingFooter(), r.readingFooterWarning(), r.readingMarks())
	r.paintQuickHandle(canvas)
	if y == 0 {
		r.paintReaderBattery(canvas)
		r.paintNightHint(canvas)
		if !r.touchLocked {
			r.paintFold(canvas)
		}
	}
	if r.deviceOptions.ShowClock && y == 0 {
		clock := time.Now().Format("15:04")
		write(canvas, r.style.settingsDetail, canvas.Bounds().Max.X-margin-measure(r.style.settingsDetail, clock), 76, clock, muted)
	}
	return canvas
}

func (r *reader) readingMarks() readingMarks {
	marks := readingMarks{highlights: r.highlights, notes: r.notes, account: r.annotationViewerAccount()}
	if r.settings == settingsHighlight || r.settings == settingsDictionary && !r.dictionary.card.Empty() {
		marks.selection = r.highlightDraft.value
	}
	return marks
}

func (r *reader) readingSelectionRegion(area image.Rectangle) *image.Gray {
	canvas := image.NewGray(area)
	rect(canvas, area, white)
	page := r.pages[r.current]
	paintReadingLines(canvas, page, r.book.chapters[page.chapter], r.layoutFace(), r.readingOptions.normalized(), r.bookStroke, r.activeAnchor(), 0, r.readingMarks())
	return canvas
}

func (r *reader) homeCanvas(feedback homeFeedback) *image.Gray {
	var progress *page
	if r.saved >= 0 {
		progress = &r.pages[r.saved]
	}
	canvas := paintHome(r.style, r.labels, r.book, progress, r.notice, !r.automatic, feedback)
	r.paintReaderBattery(canvas)
	r.paintQuickHandle(canvas)
	return canvas
}

func (r *reader) showShelf(ctx context.Context, feedback shelfFeedback, flash bool) error {
	return r.present(ctx, r.shelfCanvas(feedback), flash)
}

func (r *reader) shelfCanvas(feedback shelfFeedback) *image.Gray {
	if r.shelfSearch != nil {
		canvas := r.shelfSearchCanvas()
		r.paintReaderBattery(canvas)
		return canvas
	}
	r.shelf.loadVisibleCachedCovers()
	totals := r.shelfReadingTotals()
	canvas := paintShelf(r.style, r.labels, r.shelf, r.notice, feedback, r.shelfOpeningIndex, r.deviceOptions.Dark, totals != nil)
	offerLink := r.canLinkHomeBook()
	if totals != nil {
		band := image.Rect(margin, 1230, right, 1428)
		if offerLink {
			band = image.Rect(margin, 1190, right, 1330)
		}
		r.paintReadingTotalsBand(canvas, totals, band)
	}
	if offerLink {
		area := bookLinkHomeArea(totals)
		centeredText(canvas, r.style.settingsDetail, canvas.Bounds(), r.bookLinkHint(), area.Min.Y-17, muted)
		centeredButton(canvas, r.style.ui, area, r.bookLinkCaption(), false)
	} else if totals == nil && r.shelfShowsReadingDetails() {
		for line, text := range r.editionLinkLines() {
			centeredText(canvas, r.style.settingsDetail, canvas.Bounds(), text, 1532+line*44, muted)
		}
	}
	r.paintReaderBattery(canvas)
	r.paintQuickHandle(canvas)
	return canvas
}

func (r *reader) present(ctx context.Context, canvas *image.Gray, flash bool) error {
	full := flash || r.refreshes >= partialRefreshLimit
	if err := r.panel.show(ctx, r.displayFrame(canvas), full); err != nil {
		return err
	}
	if r.retomada.ativa && r.settings == settingsClosed {
		r.confirmarRetomadaLeituraExibida()
	}
	r.quickHandleRedraw = false
	if full {
		r.refreshes = 0
	} else {
		r.refreshes++
	}
	if r.reading && r.settings == settingsClosed && !r.touchLocked && r.readingQuickHint && r.quickHandleUntil.IsZero() {
		r.quickHandleUntil = time.Now().Add(quickHandleDuration)
	}
	if r.reading && r.settings == settingsQuick && !r.deviceOptions.QuickControlsOpened && r.data != "" {
		options := r.deviceOptions
		options.QuickControlsOpened = true
		if err := r.setDeviceOptions(options); err != nil {
			log.Printf("salvar dica dos Controles rápidos: %v", err)
		}
		r.readingQuickHint = false
	}
	if !r.started {
		r.started = true
		r.recordProof("primeira tela: %s", r.screenKind())
	}
	return nil
}

func (r *reader) screenKind() string {
	if r.settings != settingsClosed {
		return "configurações"
	}
	if !r.reading {
		return "estante"
	}
	return "leitura"
}

// Os formatos são mensagens fixas do Reader. Nunca expanda erros ou texto
// livre de um livro, serviço ou aparelho no arquivo exportável.
func diagnosticArgument(arg any) bool {
	switch value := arg.(type) {
	case int, int64, bool:
		return true
	case string:
		switch value {
		case "estante", "leitura", "configurações", "gerar código", "verificar conexão",
			"U", "D", "", "trava de retrato", "sensor físico", "última rotação física", "sensor da interface nativa",
			"USB", "descanso", "volume disponível", "primeiro quadro", "refresco completo após USB",
			"acesa", "apagada", "indisponível",
			"goingToScreenSaver", "outOfScreenSaver", "exitingScreenSaver", "readyToSuspend", "wakeupFromSuspend":
			return true
		}
	}
	return false
}

func (r *reader) recordProof(format string, args ...any) {
	for _, arg := range args {
		if !diagnosticArgument(arg) {
			return
		}
	}
	line := []byte(fmt.Sprintf(format, args...) + "\n")
	if len(line) > diagnosticLimit {
		return
	}
	if len(r.diagnostics)+len(line) > diagnosticLimit {
		r.diagnostics = nil
	}
	r.diagnostics = append(r.diagnostics, line...)
	if r.proofLog == "" {
		return
	}
	file, err := os.OpenFile(r.proofLog, os.O_WRONLY|os.O_APPEND, 0600)
	if err == nil {
		var info os.FileInfo
		info, err = file.Stat()
		if err == nil && info.Size()+int64(len(line)) > diagnosticLimit {
			err = file.Truncate(0)
		}
		if err == nil {
			_, err = file.Write(line)
		}
		err = errors.Join(err, file.Sync(), file.Close())
	}
	if err != nil {
		log.Printf("registrar prova: %v", err)
	}
}

func (r *reader) showAndSave(ctx context.Context, flash bool) error {
	if err := r.show(ctx, flash); err != nil {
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

func (r *reader) flushReading() {
	if err := r.saveReading(); err != nil {
		log.Printf("salvar posição: %v", err)
		r.notice = r.labels.saveFailed
	} else if r.notice == r.labels.saveFailed {
		r.notice = ""
	}
}

func (r *reader) saveReading() error {
	r.pageSaveDue = time.Time{}
	if r.pageSaveWork != nil {
		r.finishPageSave(<-r.pageSaveWork)
	}
	if !r.readingPending {
		return nil
	}
	// A âncora salva pode indicar um ponto dentro da página atual.
	if r.current != r.saved || r.readingAnchorPending {
		started := time.Now()
		if err := storeAnchor(r.position, r.activeAnchor()); err != nil {
			return err
		}
		if !r.launchedAt.IsZero() {
			log.Printf("gravar posição: %d ms", time.Since(started).Milliseconds())
		}
		r.saved = r.current
		r.readingAnchorPending = false
		r.updateShelfProgress()
	}
	if err := r.rememberBook(); err != nil {
		return err
	}
	r.readingPending = false
	return nil
}

func (r *reader) activate(ctx context.Context, flash bool) error {
	// A Biblioteca pode ter enviado regiões de capa ao painel e-ink.
	// Substitua o quadro inteiro ao passar da Biblioteca para a leitura.
	flash = flash || (!r.reading && r.shelf != nil)
	if !r.reading {
		r.quickHandleUntil = time.Time{}
	}
	if r.positionRecovery {
		r.settings = settingsPositionRecovery
		return r.show(ctx, false)
	}
	r.current = max(r.saved, 0)
	if !r.reading && r.integrationSync != nil && r.book != nil {
		client := r.integrationSync
		key, err := integrationBookKey(r.book.partialKey, client.device.BookSecret)
		if err == nil && client.links.books[key] && client.links.refs[key] != "" {
			r.captureBookBase(r.book, client.links.refs[key])
		}
	}
	r.reading = true
	r.promptReadingReminder()
	return r.showAndSave(ctx, flash)
}

func (r *reader) turn(ctx context.Context, delta int) error {
	if r.retomada.ativa || r.bookLink != nil {
		return nil
	}
	if r.settings == settingsPDF {
		return r.turnPDF(ctx, delta)
	}
	if r.settings == settingsDictionary {
		return r.moveDictionary(ctx, delta)
	}
	if r.settings == settingsBookSearch {
		return r.moveBookSearch(ctx, delta)
	}
	if r.settings == settingsChapters {
		return r.moveChapters(ctx, delta)
	}
	if r.settings == settingsBookFinish {
		if delta < 0 {
			r.settings = settingsClosed
			return r.show(ctx, true)
		}
		return nil
	}
	if r.settings != settingsClosed {
		return nil
	}
	if !r.reading {
		if r.shelf != nil {
			return r.navigateShelf(ctx, delta)
		}
		if delta > 0 {
			return r.openFromHome(ctx)
		}
		return nil
	}
	next := r.current + delta
	if next == len(r.pages) && delta == 1 && r.book != nil && len(r.pages) > 0 {
		return r.openBookFinish(ctx)
	}
	if next < 0 || next >= len(r.pages) {
		return nil
	}
	r.hideQuickHandle()
	r.nightHint = false
	r.readingWarning = ""
	now := time.Now()
	r.expireReadingSession(now)
	if delta == 1 {
		r.recordReadingPace(now)
	}
	crossedChapter := r.pages[next].chapter != r.pages[r.current].chapter
	r.current, r.viewAnchor = next, r.pages[next].start
	if err := r.showAndSave(ctx, crossedChapter); err != nil {
		return err
	}
	if delta == 1 {
		r.session.pages++
	}
	return nil
}

func (r *reader) home(ctx context.Context) error {
	var deadline time.Time
	if r.reading {
		canvas := r.readingCanvas(true)
		var err error
		deadline, err = r.showButtonPress(ctx, canvas)
		if err != nil {
			return err
		}
	}
	return r.openHome(ctx, deadline, false)
}

func (r *reader) openHome(ctx context.Context, deadline time.Time, showLibrary bool) error {
	r.captureReading()
	r.finishReadingSession(time.Now())
	wasReading := r.reading
	if wasReading {
		r.hideQuickHandle()
	}
	r.reading = false
	r.flushReading()
	r.saveRecentShelf()
	r.refreshShelf()
	if wasReading && r.shelf != nil {
		r.updateShelfProgress()
		r.shelf.continueView = !showLibrary && r.shelf.activeBook() >= 0
		if showLibrary {
			r.shelf.page, r.shelf.query = 0, ""
		}
	}
	canvas := r.screenCanvas()
	if err := waitForButton(ctx, deadline); err != nil {
		return err
	}
	return r.present(ctx, canvas, wasReading)
}

const buttonFeedbackDuration = 120 * time.Millisecond

func (r *reader) showButtonPress(ctx context.Context, canvas *image.Gray) (time.Time, error) {
	if err := r.panel.show(ctx, r.displayFrame(canvas), false); err != nil {
		return time.Time{}, err
	}
	r.refreshes++
	// Prepare the destination while the pressed state is visible.
	return time.Now().Add(buttonFeedbackDuration), nil
}

func waitForButton(ctx context.Context, deadline time.Time) error {
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(remaining)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *reader) confirmButton(ctx context.Context, canvas *image.Gray) error {
	deadline, err := r.showButtonPress(ctx, canvas)
	if err != nil {
		return err
	}
	return waitForButton(ctx, deadline)
}

// Confirm settings by updating the affected part of the display and start
// the action as soon as that feedback is visible.
func (r *reader) confirmSetting(ctx context.Context, area image.Rectangle) error {
	frame := r.displayFrame(r.settingsCanvas(area))
	if panel, ok := r.panel.(regionDisplay); ok && !area.Empty() {
		if err := panel.showRegion(ctx, frame, area); err != nil {
			return err
		}
	} else if err := r.panel.show(ctx, frame, false); err != nil {
		return err
	}
	r.refreshes++
	return nil
}

func (r *reader) openFromHome(ctx context.Context) error {
	if err := r.confirmButton(ctx, r.homeCanvas(homeOpening)); err != nil {
		return err
	}
	return r.activate(ctx, false)
}

func (r *reader) touch(ctx context.Context, point image.Point) (exit bool, err error) {
	g := r.screenGeometry()
	switch {
	case r.settings == settingsAbout && !r.automatic && point.In(aboutExitArea):
		return true, r.confirmSetting(ctx, aboutExitArea)
	case r.settings != settingsClosed:
		return false, r.touchSettings(ctx, point)
	case r.retomada.ativa:
		return false, r.touchRetomadaLeitura(ctx, point)
	case r.bookLink != nil:
		return false, r.touchBookLink(ctx, point)
	case r.reading && r.touchLocked:
		return false, nil
	case !r.reading && r.shelfSearch != nil:
		return false, r.touchShelfSearch(ctx, point)
	case r.reading && point.In(g.topRight(foldTouchArea)):
		return false, r.toggleFold(ctx)
	case r.reading && point.In(g.strip()):
		return false, r.touchQuickHandle(ctx, point)
	case !r.reading && point.In(quickHandle) && (r.shelf == nil || !point.In(shelfSettings) && !point.In(shelfSearchButton)):
		return false, r.touchQuickHandle(ctx, point)
	case r.reading && point.In(g.jump()):
		r.settings = settingsJump
		r.readingJump = jumpForm{}
		return false, r.show(ctx, false)
	case r.reading && point.In(g.status()):
		return false, r.cycleReadingFooter(ctx)
	case r.reading && point.In(g.home()):
		return false, r.home(ctx)
	case r.reading && point.Y >= bodyArea.Min.Y && point.Y < g.footerTop() && point.X < g.w/3:
		return false, r.turn(ctx, -1)
	case r.reading && point.Y >= bodyArea.Min.Y && point.Y < g.footerTop():
		return false, r.turn(ctx, 1)
	case !r.reading && r.shelf == nil && !r.automatic && point.In(exitFooterArea):
		return true, r.confirmButton(ctx, r.homeCanvas(homeExiting))
	case !r.reading && r.shelf != nil:
		return false, r.touchShelf(ctx, point)
	case !r.reading && point.In(resumeArea):
		return false, r.openFromHome(ctx)
	}
	return false, nil
}

func (r *reader) simulate(ctx context.Context) error {
	defer r.captureReading()
	if err := r.show(ctx, true); err != nil {
		return err
	}
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var err error
		switch scanner.Text() {
		case "open":
			if r.shelf != nil && !r.reading {
				err = r.openShelfBook(ctx, r.shelf.selected)
			} else if !r.reading {
				err = r.openFromHome(ctx)
			} else {
				err = r.activate(ctx, true)
			}
		case "next":
			err = r.turn(ctx, 1)
		case "previous":
			err = r.turn(ctx, -1)
		case "home":
			err = r.home(ctx)
		case "settings":
			if r.settings == settingsQuick {
				_, _, settings, _ := r.quickActions()
				err = r.touchSettings(ctx, settings.Min)
			} else {
				err = r.openSettings(ctx)
			}
		case "quick":
			err = r.openQuick(ctx)
		case "text":
			if !r.reading {
				return errors.New("abra um livro para ajustar a tipografia")
			}
			err = r.startTypography(ctx)
		case "sync":
			if !r.syncAvailable() || r.settings != settingsReady && r.settings != settingsQuick {
				return fmt.Errorf("Sincronizar requer um servidor e os Ajustes rápidos ou Configurações")
			}
			if r.settings == settingsQuick {
				_, sync, _, _ := r.quickActions()
				err = r.touchQuick(ctx, sync.Min)
			} else {
				err = r.syncFromSettings(ctx)
			}
		case "sleep":
			r.captureReading()
			err = r.panel.show(ctx, r.sleepCanvas(), true)
		case "exit":
			return nil
		default:
			return fmt.Errorf("comando inválido: %q", scanner.Text())
		}
		if err != nil {
			return err
		}
	}
	return scanner.Err()
}
