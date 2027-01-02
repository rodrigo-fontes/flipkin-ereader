package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const pendingWipeMarker = "limpeza-pendente.json"

var errPendingWipeBlocksPairing = errors.New("limpeza pendente bloqueia novo pareamento")

// Máquina de estados da limpeza:
//
//   - posicoes/limpeza-pendente.json (visível por USB): só {"pendente":true}.
//   - <diretório do pareamento>/limpeza-pendente.json: o aviso e o SHA-256 do
//     token, para a retomada reconhecer o pareamento que pediu a limpeza.
//
// Desparear e apagar grava o marcador privado antes do público; sem o privado,
// nada é desfeito. Depois vêm a credencial, posicoes/ e a integração. Os
// marcadores só saem quando tudo foi apagado; até lá, a abertura, a biblioteca
// e a abertura de livro retomam, e o novo pareamento fica bloqueado. Um
// pareamento ativo com outro resumo descarta o marcador sem ser tocado.
type pendingWipeState struct {
	Pending     bool   `json:"pendente"`
	TokenDigest string `json:"token_sha256,omitempty"`
}

func tokenDigest(token string) string {
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (st pendingWipeState) hasDigest() bool {
	raw, err := hex.DecodeString(st.TokenDigest)
	return err == nil && len(raw) == sha256.Size
}

func (st pendingWipeState) matchesDevice(d pairedDevice) bool {
	return st.TokenDigest == tokenDigest(d.Token)
}

var (
	accountWipeButton     = image.Rect(margin, 708, right, 828)
	accountUnpairKeepCard = image.Rect(margin, 326, right, 556)
	accountUnpairWipeCard = image.Rect(margin, 580, right, 848)
	accountModalCancel    = image.Rect(margin, 1480, width/2-12, 1600)
	accountModalConfirm   = image.Rect(width/2+12, 1480, right, 1600)
)

type wipePendingSummary struct {
	count int
	err   error
}

type accountWipeResult struct {
	err error
}

func (r *reader) canOpenLocalWipe() bool {
	return r.data != "" && r.accountDevice().Token == "" && r.wipeWork == nil && r.disconnectWork == nil
}

func (r *reader) countAllPendingUploads() wipePendingSummary {
	var dirs []string
	if statePath := r.statePathForWipe(); statePath != "" {
		dirs = append(dirs, filepath.Dir(statePath))
	}
	if r.data != "" {
		legacy := filepath.Join(r.data, "integracao")
		if len(dirs) == 0 || filepath.Clean(dirs[0]) != filepath.Clean(legacy) {
			dirs = append(dirs, legacy)
		}
	}
	var summary wipePendingSummary
	for _, dir := range dirs {
		count, err := countIntegrationDirPending(dir)
		summary.count += count
		if err != nil && summary.err == nil {
			summary.err = err
		}
	}
	pendingNotes, err := countUnsentSyncedNotes(r.data, dirs)
	summary.count += pendingNotes
	if err != nil && summary.err == nil {
		summary.err = err
	}
	return summary
}

func countIntegrationDirPending(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	total := 0
	var firstErr error
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), "._") || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := entry.Name()
		path := filepath.Join(dir, name)
		switch {
		case strings.HasPrefix(name, "fila-"):
			_, items, err := readOfflineQueue(path, "")
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			total += len(items)
		case strings.HasPrefix(name, "conclusoes-"):
			completions, err := loadPendingCompletions(path)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			total += len(completions)
		case strings.HasPrefix(name, "sessoes-"):
			sessions, err := loadPendingReadingSessions(path)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			for _, s := range sessions {
				if s.ReadingActivity || s.StartProgress != s.EndProgress {
					total++
				}
			}
		}
	}
	return total, firstErr
}

// countUnsentSyncedNotes soma notas/citações marcadas para sincronizar que ainda
// não entraram (ou têm edição mais nova que a versão registrada) na fila offline.
func countUnsentSyncedNotes(data string, integrationDirs []string) (int, error) {
	if data == "" {
		return 0, nil
	}
	notesDir := filepath.Join(data, "notas")
	files, err := os.ReadDir(notesDir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	stagedByAccount := make(map[string]map[string]queuedNoteState)
	for _, dir := range integrationDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasPrefix(entry.Name(), "fila-") || filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			queue, _, err := readOfflineQueue(filepath.Join(dir, entry.Name()), "")
			if err != nil || len(queue.Notes) == 0 {
				continue
			}
			target := stagedByAccount[queue.Account]
			if target == nil {
				target = make(map[string]queuedNoteState, len(queue.Notes))
				stagedByAccount[queue.Account] = target
			}
			for id, st := range queue.Notes {
				if st.Version > target[id].Version {
					target[id] = st
				}
			}
		}
	}
	total := 0
	var firstErr error
	for _, file := range files {
		if file.IsDir() || strings.HasPrefix(file.Name(), "._") || filepath.Ext(file.Name()) != ".json" || file.Type()&os.ModeSymlink != 0 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(notesDir, file.Name()))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		var notes []readingNote
		if err := json.Unmarshal(raw, &notes); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, note := range notes {
			if note.Sync == nil || note.Sync.Account == "" || note.Sync.Version == 0 {
				continue
			}
			st := stagedByAccount[note.Sync.Account][note.ID]
			if st.Version >= note.Sync.Version {
				continue
			}
			if note.Deleted && st.RemoteID == "" {
				continue
			}
			total++
		}
	}
	return total, firstErr
}

func (r *reader) pendingWipeWarningText(summary wipePendingSummary) string {
	if summary.count > 0 {
		if summary.count == 1 {
			return r.pairingText(
				"1 registro ainda não foi enviado ao app. Se apagar agora, ele será perdido. Cancele para sincronizar antes.",
				"1 record has not been uploaded to the app yet. If you delete now, it will be lost. Cancel to sync first.",
				"1 registro aún no se envió a la app. Si borras ahora, se perderá. Cancela para sincronizar antes.",
			)
		}
		return fmt.Sprintf(r.pairingText(
			"%d registros ainda não foram enviados ao app. Se apagar agora, eles serão perdidos. Cancele para sincronizar antes.",
			"%d records have not been uploaded to the app yet. If you delete now, they will be lost. Cancel to sync first.",
			"%d registros aún no se enviaron a la app. Si borras ahora, se perderán. Cancela para sincronizar antes.",
		), summary.count)
	}
	if summary.err != nil {
		return r.pairingText(
			"Não foi possível conferir todos os envios pendentes. Se apagar agora, registros não sincronizados serão perdidos.",
			"Could not check all pending uploads. If you delete now, unsynced records will be lost.",
			"No se pudieron comprobar todos los envíos pendientes. Si borras ahora, los registros sin sincronizar se perderán.",
		)
	}
	return ""
}

func (summary wipePendingSummary) hasWarning() bool {
	return summary.count > 0 || summary.err != nil
}

func (r *reader) flushAndCountPendingUploads() wipePendingSummary {
	r.captureReading()
	r.finishReadingSession(time.Now())
	return r.countAllPendingUploads()
}

func pendingWipeMarkerPaths(dataDir, statePath string) []string {
	var paths []string
	add := func(dir string) {
		if dir == "" {
			return
		}
		p := filepath.Join(filepath.Clean(dir), pendingWipeMarker)
		for _, existing := range paths {
			if existing == p {
				return
			}
		}
		paths = append(paths, p)
	}
	if statePath != "" {
		add(filepath.Dir(statePath))
	}
	add(dataDir)
	return paths
}

func allPendingWipeMarkerPaths(dataDir, statePath string) []string {
	paths := pendingWipeMarkerPaths(dataDir, statePath)
	if dataDir != "" {
		legacy := filepath.Join(filepath.Clean(dataDir), "integracao", pendingWipeMarker)
		found := false
		for _, p := range paths {
			if p == legacy {
				found = true
				break
			}
		}
		if !found {
			paths = append(paths, legacy)
		}
	}
	return paths
}

func writePendingWipeMarker(dataDir, statePath string) error {
	var target pairedDevice
	if statePath != "" {
		if current, err := loadPairedDevice(statePath); err == nil {
			target = current
		}
	}
	return writePendingWipeMarkerForDevice(dataDir, statePath, target)
}

// writePendingWipeMarkerForDevice grava primeiro o marcador privado, que é
// obrigatório enquanto há token. Sem token, basta um dos dois: disco cheio não
// impede apagar. Em erro, não sobra marcador.
func writePendingWipeMarkerForDevice(dataDir, statePath string, target pairedDevice) error {
	private := ""
	if statePath != "" {
		private = filepath.Join(filepath.Dir(statePath), pendingWipeMarker)
	}
	var errs []error
	written := 0
	var created []string
	paths := pendingWipeMarkerPaths(dataDir, statePath)
	for _, path := range paths {
		state := pendingWipeState{Pending: true}
		if path == private {
			state.TokenDigest = tokenDigest(target.Token)
		}
		_, statErr := os.Lstat(path)
		err := storeWipeMarker(path, state)
		if err == nil {
			written++
			continue
		}
		errs = append(errs, err)
		if errors.Is(statErr, os.ErrNotExist) {
			created = append(created, path)
		}
		if path == private && target.Token != "" {
			break
		}
	}
	// Com token, a falha do privado interrompe antes de qualquer outra gravação.
	if len(paths) > 0 && written == 0 {
		// Só sai o que esta chamada deixou; o marcador anterior continua valendo.
		for _, path := range created {
			_ = os.Remove(path)
		}
		return errors.Join(errs...)
	}
	return nil
}

var storeWipeMarker = storePendingWipeMarker

func storePendingWipeMarker(path string, state pendingWipeState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return writeAtomic(dir, path, func(file *os.File) error {
		_, err := file.Write(append(raw, '\n'))
		return err
	})
}

func loadPendingWipeMarker(dataDir, statePath string) (pendingWipeState, bool) {
	found := false
	private := ""
	if statePath != "" {
		private = filepath.Join(filepath.Dir(statePath), pendingWipeMarker)
	}
	for _, path := range allPendingWipeMarkerPaths(dataDir, statePath) {
		info, err := os.Lstat(path)
		if err != nil {
			continue
		}
		found = true
		var st pendingWipeState
		valid := false
		if info.Mode().IsRegular() {
			raw, err := os.ReadFile(path)
			valid = err == nil && json.Unmarshal(raw, &st) == nil && st.Pending
		}
		// Só o privado traz um resumo em que se pode confiar.
		if path != private {
			st.TokenDigest = ""
		}
		if valid {
			return st, true
		}
		if path == private {
			break
		}
	}
	return pendingWipeState{Pending: found}, found
}

func hasPendingWipeMarker(dataDir, statePath string) bool {
	_, ok := loadPendingWipeMarker(dataDir, statePath)
	return ok
}

func removePendingWipeMarkers(dataDir, statePath string) error {
	var errs []error
	for _, path := range allPendingWipeMarkerPaths(dataDir, statePath) {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (r *reader) protectedBookPaths() []string {
	var out []string
	add := func(p string) {
		clean := filepath.Clean(strings.TrimSpace(p))
		if clean == "" || clean == "." {
			return
		}
		if abs, err := filepath.Abs(clean); err == nil {
			clean = abs
		}
		for _, existing := range out {
			if existing == clean {
				return
			}
		}
		out = append(out, clean)
		if real, err := filepath.EvalSymlinks(clean); err == nil && real != "" {
			for _, existing := range out {
				if existing == real {
					return
				}
			}
			out = append(out, real)
		}
	}
	if r.shelf != nil {
		primary, legacy := resolveLibraryDirs(r.shelf.dir)
		add(r.shelf.dir)
		add(primary)
		add(legacy)
		add(r.shelf.sample)
	}
	add(r.bookPath)
	return out
}

func normalizeComparePath(p string) string {
	clean := filepath.Clean(strings.TrimSpace(p))
	if clean == "" || clean == "." {
		return ""
	}
	if abs, err := filepath.Abs(clean); err == nil {
		return abs
	}
	return clean
}

func pathSameOrInside(candidate, dir string) bool {
	c := normalizeComparePath(candidate)
	d := normalizeComparePath(dir)
	if c == "" || d == "" {
		return false
	}
	if c == d {
		return true
	}
	rel, err := filepath.Rel(d, c)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isBookFileByName(name string) bool {
	return readerBookFile(name) || isPDFBook(name)
}

// isReaderDataFile reconhece o que o Reader grava, inclusive temporários de
// writeAtomic, cópias de recuperação e arquivos isolados como .corrompido.
func isReaderDataFile(name string) bool {
	switch filepath.Ext(name) {
	case ".json", ".terminado", ".corrompido":
		return true
	}
	return strings.HasPrefix(name, ".escrevendo-") ||
		strings.Contains(name, ".json.") || strings.Contains(name, ".terminado.")
}

func dirConflictsWithProtected(targetDir string, protected []string) (exactProtected, insideProtected, containsLibrary bool) {
	candidates := []string{normalizeComparePath(targetDir)}
	if real, err := filepath.EvalSymlinks(targetDir); err == nil && real != "" {
		candidates = append(candidates, normalizeComparePath(real))
	}
	for _, cand := range candidates {
		if cand == "" {
			continue
		}
		for _, prot := range protected {
			if prot == "" {
				continue
			}
			info, statErr := os.Lstat(prot)
			if (statErr == nil && !info.IsDir()) || (isBookFileByName(prot) && statErr != nil) {
				if cand == prot {
					exactProtected = true
				} else if pathSameOrInside(prot, cand) {
					containsLibrary = true
				}
				continue
			}
			if cand == prot {
				exactProtected = true
			} else if pathSameOrInside(cand, prot) {
				insideProtected = true
			} else if pathSameOrInside(prot, cand) {
				containsLibrary = true
			}
		}
	}
	return exactProtected, insideProtected, containsLibrary
}

func isProtectedExactFile(targetPath string, protected []string) bool {
	cand := normalizeComparePath(targetPath)
	real, _ := filepath.EvalSymlinks(targetPath)
	real = normalizeComparePath(real)
	for _, prot := range protected {
		if prot != "" && (cand == prot || (real != "" && real == prot)) {
			return true
		}
	}
	return false
}

// statePathForWipe vale mesmo quando a integração não abriu (estado ilegível).
func (r *reader) statePathForWipe() string {
	if r.integrationSync != nil && r.integrationSync.statePath != "" {
		return r.integrationSync.statePath
	}
	return r.pairingStatePath
}

func (r *reader) hasPendingWipe() bool {
	return hasPendingWipeMarker(r.data, r.statePathForWipe())
}

func (r *reader) resumePendingWipeOnStartup() error {
	statePath := r.statePathForWipe()
	marker, exists := loadPendingWipeMarker(r.data, statePath)
	if !exists {
		return nil
	}
	// Nunca mexer em outro pareamento: se já existe um pareamento ativo diferente
	// daquele que pediu a limpeza, descarta o marcador órfão sem tocar na conta nova.
	// Sem um resumo válido não há como provar que é outro: a limpeza fica
	// pendente (o que bloqueia parear) e nada é apagado nem despareado sozinho.
	keepInDoubt := func() error {
		r.wipeIncomplete = true
		r.settingsNotice = r.wipeIncompleteNoticeText()
		return nil
	}
	if statePath != "" {
		current, err := loadPairedDevice(statePath)
		if err == nil && current.Token != "" && !marker.matchesDevice(current) {
			if !marker.hasDigest() {
				return keepInDoubt()
			}
			_ = removePendingWipeMarkers(r.data, statePath)
			r.wipeIncomplete = false
			return nil
		}
	}
	if r.integrationSync != nil && r.integrationSync.device.Token != "" {
		if !marker.matchesDevice(r.integrationSync.device) {
			if !marker.hasDigest() {
				return keepInDoubt()
			}
			_ = removePendingWipeMarkers(r.data, statePath)
			r.wipeIncomplete = false
			return nil
		}
		_ = r.integrationSync.clearPairingSkippingAnnotations(false, true)
	}
	err := wipeDeviceReadingDataWithoutNewMarker(r.data, statePath, r.protectedBookPaths()...)
	r.resetInMemoryReadingData()
	if err != nil {
		r.wipeIncomplete = true
		r.settingsNotice = r.wipeIncompleteNoticeText()
		return err
	}
	r.wipeIncomplete = false
	r.accountDataCleaned = true
	r.settingsNotice = r.wipeCleanedNoticeText()
	return nil
}

func (r *reader) wipeIncompleteNoticeText() string {
	return r.pairingText(
		"A limpeza anterior não terminou. Toque em Apagar anotações e leituras deste Reader antes de parear ou entregar o aparelho.",
		"The previous cleanup did not finish. Tap Delete notes and reading data from this Reader before pairing or handing over the device.",
		"El borrado anterior no terminó. Toca Borrar anotaciones y lecturas de este Reader antes de emparejar o entregar el dispositivo.",
	)
}

func wipeDeviceReadingData(dataDir, statePath string, protectedPaths ...string) error {
	// Sem marcador, uma exclusão parcial não teria como ser retomada.
	if err := writePendingWipeMarker(dataDir, statePath); err != nil && !hasPendingWipeMarker(dataDir, statePath) {
		return err
	}
	return wipeDeviceReadingDataWithoutNewMarker(dataDir, statePath, protectedPaths...)
}

func wipeDeviceReadingDataWithoutNewMarker(dataDir, statePath string, protectedPaths ...string) error {
	var errs []error
	if dataDir != "" {
		if err := cleanPosicoesDirectory(dataDir, protectedPaths); err != nil {
			errs = append(errs, err)
		}
	}
	if statePath != "" {
		if err := cleanIntegrationDirectory(statePath, protectedPaths); err != nil {
			errs = append(errs, err)
		}
	}
	legacyState := ""
	if dataDir != "" {
		legacyState = filepath.Join(dataDir, "integracao", integrationState)
	}
	if legacyState != "" && filepath.Clean(legacyState) != filepath.Clean(statePath) {
		if info, err := os.Lstat(filepath.Dir(legacyState)); err == nil && info.IsDir() {
			if err := cleanIntegrationDirectory(legacyState, protectedPaths); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	// Os marcadores só saem depois de a exclusão estar no disco.
	if err := syncDisks(); err != nil {
		return err
	}
	return removePendingWipeMarkers(dataDir, statePath)
}

func cleanPosicoesDirectory(dataDir string, protectedPaths []string) error {
	exactLib, insideLib, _ := dirConflictsWithProtected(dataDir, protectedPaths)
	exactOrInsideLib := exactLib || insideLib
	entries, err := os.ReadDir(dataDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(dataDir, name)
		if isProtectedExactFile(path, protectedPaths) || isBookFileByName(name) {
			continue
		}
		switch name {
		case booksMigratedMarker, pendingWipeMarker:
			continue
		case settingsFilename:
			if err := clearAutoSyncPreferences(dataDir); err != nil {
				errs = append(errs, err)
			}
			continue
		case "integracao":
			if entry.IsDir() {
				if err := cleanIntegrationDirectory(filepath.Join(path, integrationState), protectedPaths); err != nil {
					errs = append(errs, err)
				}
				continue
			}
		}
		if entry.IsDir() {
			subExact, _, subContains := dirConflictsWithProtected(path, protectedPaths)
			if subExact || subContains {
				continue
			}
			if exactOrInsideLib {
				// dataDir coincide ou está dentro da pasta da biblioteca: só remova
				// subpastas conhecidas do próprio Reader, nunca subpastas de livros do usuário.
				if name != "grifos" && name != "notas" && name != "miniaturas" {
					continue
				}
			}
			if err := removeDirPreservingBooks(path, protectedPaths); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if exactOrInsideLib && !isReaderDataFile(name) {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// removeDirPreservingBooks remove recursivamente o diretório de rastros sem
// apagar livros (.epub/.pdf) nem diretórios exatos ou ancestrais da biblioteca.
func removeDirPreservingBooks(dir string, protectedPaths []string) error {
	subExact, _, subContains := dirConflictsWithProtected(dir, protectedPaths)
	if subExact || subContains {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	keptAny := false
	for _, entry := range entries {
		name := entry.Name()
		child := filepath.Join(dir, name)
		if isProtectedExactFile(child, protectedPaths) || isBookFileByName(name) {
			keptAny = true
			continue
		}
		if entry.IsDir() {
			cExact, _, cContains := dirConflictsWithProtected(child, protectedPaths)
			if cExact || cContains {
				keptAny = true
				continue
			}
			if err := removeDirPreservingBooks(child, protectedPaths); err != nil {
				errs = append(errs, err)
			}
			if _, statErr := os.Lstat(child); statErr == nil {
				keptAny = true
			}
			continue
		}
		if err := os.Remove(child); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
			keptAny = true
		}
	}
	if !keptAny {
		if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func cleanIntegrationDirectory(statePath string, protectedPaths ...[]string) error {
	var protected []string
	if len(protectedPaths) > 0 {
		protected = protectedPaths[0]
	}
	dir := filepath.Dir(statePath)
	if info, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	} else if !info.IsDir() {
		return errors.New("diretório da integração inválido")
	}
	exactLib, insideLib, _ := dirConflictsWithProtected(dir, protected)
	exactOrInsideLib := exactLib || insideLib
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return err
	}
	defer unlock()

	stateName := filepath.Base(statePath)
	var errs []error
	current, stateErr := loadPairedDevice(statePath)
	if stateErr == nil && validDeviceID(current.DeviceID) {
		cleared := pairedDevice{DeviceID: current.DeviceID, Name: current.Name, deviceClock: current.deviceClock}
		if err := storePairedDevice(statePath, cleared); err != nil {
			errs = append(errs, err)
		}
	} else if stateErr != nil && !errors.Is(stateErr, os.ErrNotExist) {
		if err := os.Remove(statePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == stateName || name == "fila.lock" || name == pendingWipeMarker {
			continue
		}
		path := filepath.Join(dir, name)
		if isProtectedExactFile(path, protected) || isBookFileByName(name) {
			continue
		}
		if entry.IsDir() {
			cExact, _, cContains := dirConflictsWithProtected(path, protected)
			if cExact || cContains || exactOrInsideLib {
				continue
			}
			if err := removeDirPreservingBooks(path, protected); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if exactOrInsideLib && !isReaderDataFile(name) {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (r *reader) resetInMemoryReadingData() {
	r.pageSaveDue = time.Time{}
	if r.pageSaveWork != nil {
		<-r.pageSaveWork
		r.pageSaveWork = nil
	}
	r.readingPending = false
	r.readingAnchorPending = false
	r.positionRecovery = false
	r.deferredRemoteMove = nil
	r.readingWarning = ""
	r.notice = ""
	r.highlights = nil
	r.highlightDraft = highlightSelection{}
	r.notes = nil
	r.noteForm = readingNoteForm{}
	r.notebook = nil
	r.notebookScreen = 0
	r.notebookAccount = ""
	r.folds = make(map[string][]anchor)
	r.foldReadFailed = false
	r.foldsScreen = 0
	r.vocabulary = vocabularyReview{}
	r.readingJournal = readingJournal{}
	r.readingReminder = readingReminder{}
	r.session = localReadingSession{}
	r.finishBook = bookFinish{}
	r.pendingResume = nil
	r.retomada = retomadaLeituraEstado{}
	r.accountPending = 0
	r.accountPendingKnown = false
	r.autoSync = false
	r.idleSleepCover.schedule(sleepCoverSource{})
	if r.integrationSync != nil {
		r.integrationSync.links = editionLinks{}
		r.integrationSync.readingTotals = nil
		r.integrationSync.quotaUntil = time.Time{}
		if r.integrationSync.statePath != "" {
			if current, err := loadPairedDevice(r.integrationSync.statePath); err == nil {
				r.integrationSync.device = current
				r.integrationSync.queue.filename = progressQueuePath(filepath.Dir(r.integrationSync.statePath), current.Account, current.DeviceID)
				r.integrationSync.queue.account = current.Account
			}
		}
	}
	if r.book != nil {
		r.current = 0
		r.saved = -1
		if len(r.pages) > 0 {
			r.viewAnchor = r.pages[0].start
		} else {
			r.viewAnchor = anchor{}
		}
	}
	if r.shelf != nil {
		r.shelf.last = lastBook{}
		r.shelf.continueView = false
		r.shelf.recentDirty = false
		r.shelf.collections = nil
		r.shelf.collectionsError = nil
		r.shelf.metadata = nil
		r.shelf.setShelfFilter(shelfAll, "")
		for i := range r.shelf.books {
			r.shelf.books[i].savedPage = -1
			r.shelf.books[i].progress = 0
			r.shelf.books[i].completed = false
			r.shelf.books[i].readAt = time.Time{}
			r.shelf.books[i].counted = false
			r.shelf.books[i].positionKnown = false
		}
		_ = r.shelf.refresh()
	}
}

func paintChoiceCard(canvas *image.Gray, style *typography, area image.Rectangle, selected, disabled bool, pressed bool, title, detail string, maxDetailRows int) {
	border, fg, sub := ink, ink, muted
	fill := white
	if selected {
		fill = color.Gray{Y: 238}
	}
	if disabled {
		border, fg, sub = rule, color.Gray{Y: 102}, color.Gray{Y: 102}
	} else if pressed {
		fill, fg, sub = ink, white, white
	}
	roundedAction(canvas, area, 12, border)
	roundedAction(canvas, area.Inset(3), 9, fill)

	box := image.Rect(area.Min.X+28, area.Min.Y+30, area.Min.X+72, area.Min.Y+74)
	roundedAction(canvas, box, 6, fg)
	if selected {
		checkShade := white
		if !disabled && pressed {
			checkShade = ink
		}
		paintControlIcon(canvas, box.Inset(4), iconCheck, checkShade)
	} else {
		roundedAction(canvas, box.Inset(3), 3, fill)
	}
	titleX := box.Max.X + 20
	write(canvas, style.ui, titleX, area.Min.Y+64, ellipsis(style.ui, title, area.Max.X-titleX-24), fg)
	for i, line := range clippedLinesMax(style.settingsDetail, detail, area.Max.X-titleX-24, maxDetailRows) {
		write(canvas, style.settingsDetail, titleX, area.Min.Y+112+i*40, line, sub)
	}
}

func paintAlertBox(canvas *image.Gray, style *typography, top int, text string, maxRows int) int {
	if text == "" {
		return top
	}
	textWidth := right - margin - 116
	lines := clippedLinesMax(style.settingsDetail, text, textWidth, maxRows)
	boxHeight := max(108, 48+len(lines)*42)
	area := image.Rect(margin, top, right, top+boxHeight)
	roundedAction(canvas, area, 10, ink)
	roundedAction(canvas, area.Inset(3), 7, color.Gray{Y: 245})
	iconArea := image.Rect(area.Min.X+24, area.Min.Y+24, area.Min.X+72, area.Min.Y+72)
	paintControlIcon(canvas, iconArea, iconAlert, ink)
	for i, line := range lines {
		write(canvas, style.settingsDetail, area.Min.X+92, area.Min.Y+56+i*42, line, ink)
	}
	return area.Max.Y
}

func paintCompletedNoticeCard(canvas *image.Gray, style *typography, top int, label, message string) int {
	textWidth := right - margin - 56
	lines := clippedLinesMax(style.settingsDetail, message, textWidth, 3)
	boxHeight := 84 + len(lines)*42
	area := image.Rect(margin, top, right, top+boxHeight)
	roundedAction(canvas, area, 10, rule)
	roundedAction(canvas, area.Inset(2), 8, white)
	write(canvas, style.groupLabel, area.Min.X+28, area.Min.Y+44, label, muted)
	for i, line := range lines {
		write(canvas, style.settingsDetail, area.Min.X+28, area.Min.Y+90+i*42, line, ink)
	}
	return area.Max.Y
}

func (r *reader) wipeCleanedNoticeText() string {
	return r.pairingText(
		"Dados de leitura apagados deste Reader. Os livros continuam na biblioteca.",
		"Reading data deleted from this Reader. Your books remain in the library.",
		"Datos de lectura borrados de este Reader. Los libros continúan en la biblioteca.",
	)
}

func (r *reader) paintDisconnectAccountCanvas(canvas *image.Gray, pressed image.Rectangle) {
	labels, style := r.labels, r.style
	word := func(pt, en, es string) string { return shelfText(labels, pt, en, es) }
	device := r.accountDevice()
	busy := r.disconnectWork != nil

	write(canvas, style.shelfHeading, margin, 276, word("Desparear este FlipKin Reader?", "Unpair this FlipKin Reader?", "¿Desemparejar este FlipKin Reader?"), ink)

	paintChoiceCard(canvas, style, accountUnpairKeepCard, !r.unpairWipeData, busy, pressed == accountUnpairKeepCard,
		word("Só desparear (manter no aparelho)", "Unpair only (keep on device)", "Solo desemparejar (mantener en el dispositivo)"),
		word(
			"Seus grifos e notas ficam escondidos e voltam se você conectar sua conta de novo. Livros ficam aqui.",
			"Your highlights and notes stay hidden and return if you reconnect your account. Books stay here.",
			"Tus subrayados y notas quedan ocultos y vuelven si conectas tu cuenta de nuevo. Los libros quedan aquí.",
		),
		2,
	)

	paintChoiceCard(canvas, style, accountUnpairWipeCard, r.unpairWipeData, busy, pressed == accountUnpairWipeCard,
		word("Desparear e apagar meus dados", "Unpair and delete my data", "Desemparejar y borrar mis datos"),
		word(
			"Para vender ou emprestar: apaga grifos, notas, páginas marcadas, vocabulário, Meu ano e posições (inclusive por cabo USB). Os livros ficam.",
			"To sell or lend: deletes highlights, notes, bookmarks, vocabulary, My year, and positions (including via USB cable). Books stay.",
			"Para vender o prestar: borra subrayados, notas, páginas marcadas, vocabulario, Mi año y posiciones (incluso por cable USB). Los libros quedan.",
		),
		3,
	)

	nextY := accountUnpairWipeCard.Max.Y + 28
	if r.unpairWipeData && r.wipePending.hasWarning() && !r.updateRequired {
		nextY = paintAlertBox(canvas, style, nextY, r.pendingWipeWarningText(r.wipePending), 3) + 24
	}
	warningRows := paintSettingsTextMax(canvas, style, r.unpairWarning(), margin, nextY+30, right-margin, 2)
	if !r.unpairWipeData && !r.updateRequired {
		completionY := unpairNextTextY(nextY+124, nextY+30, warningRows)
		paintSettingsTextMax(canvas, style, r.unsentCompletionWarning(device), margin, completionY, right-margin, 2)
	}

	cancelState := buttonPressState(pressed == accountModalCancel)
	if busy {
		cancelState = buttonDisabled
	}
	centeredButtonState(canvas, style.ui, accountModalCancel, labels.cancel, cancelState)

	confirmLabel := word("Só desparear", "Unpair only", "Solo desemparejar")
	if r.unpairWipeData {
		confirmLabel = word("Desparear e apagar", "Unpair and delete", "Desemparejar y borrar")
		if r.wipePending.hasWarning() {
			confirmLabel = word("Apagar mesmo assim", "Delete anyway", "Borrar de todos modos")
		}
	}
	confirmState := r.disconnectState(pressed == accountModalConfirm)
	if busy {
		confirmState = buttonDisabled
		if r.unpairWipeData {
			confirmLabel = word("Despareando e apagando…", "Unpairing and deleting…", "Desemparejando y borrando…")
		} else {
			confirmLabel = word("Despareando…", "Unpairing…", "Desemparejando…")
		}
	}
	confirmFace := style.action
	if measure(confirmFace, confirmLabel) > accountModalConfirm.Dx()-32 {
		confirmFace = style.ui
	}
	if measure(confirmFace, confirmLabel) > accountModalConfirm.Dx()-32 {
		confirmFace = style.settingsDetail
	}
	primaryButtonState(canvas, confirmFace, accountModalConfirm, confirmLabel, confirmState)
}

func (r *reader) paintWipeLocalDataCanvas(canvas *image.Gray, pressed image.Rectangle) {
	labels, style := r.labels, r.style
	word := func(pt, en, es string) string { return shelfText(labels, pt, en, es) }
	busy := r.wipeWork != nil

	headingLines := clippedLinesMax(style.shelfHeading, word("Apagar anotações e leituras deste Reader?", "Delete notes and reading data from this Reader?", "¿Borrar anotaciones y lecturas de este Reader?"), right-margin, 2)
	for i, line := range headingLines {
		write(canvas, style.shelfHeading, margin, 276+i*62, line, ink)
	}
	descTop := 276 + (len(headingLines)-1)*62 + 86

	rows1 := paintSettingsTextMax(canvas, style, word(
		"Remove definitivamente deste aparelho grifos, notas, páginas marcadas, vocabulário, Meu ano, coleções e posições de leitura (inclusive por cabo USB).",
		"Permanently removes highlights, notes, bookmarks, vocabulary, My year, collections, and reading positions from this device (including via USB cable).",
		"Elimina definitivamente de este dispositivo subrayados, notas, páginas marcadas, vocabulario, Mi año, colecciones y posiciones de lectura (incluso por cable USB).",
	), margin, descTop, right-margin, 4)

	booksY := unpairNextTextY(descTop+158, descTop, rows1)
	booksText := word(
		"Os arquivos dos livros continuam no aparelho. Para removê-los também, apague a pasta livros pelo cabo USB.",
		"Book files stay on the device. To remove them too, delete the livros folder via USB cable.",
		"Los archivos de los libros continúan en el dispositivo. Para quitarlos también, borra la carpeta livros por cable USB.",
	)
	booksLines := clippedLinesMax(style.detail, booksText, right-margin, 3)
	for i, line := range booksLines {
		write(canvas, style.detail, margin, booksY+i*46, line, muted)
	}

	boxTop := unpairNextTextY(booksY+162, booksY, len(booksLines))
	if r.wipePending.hasWarning() {
		boxTop = paintAlertBox(canvas, style, boxTop, r.pendingWipeWarningText(r.wipePending), 3) + 22
	}
	afterWarn := paintAlertBox(canvas, style, boxTop, word(
		"Esta ação não pode ser desfeita no aparelho.",
		"This action cannot be undone on the device.",
		"Esta acción no se puede deshacer en el dispositivo.",
	), 2)
	if r.settingsNotice != "" {
		paintSettingsTextMax(canvas, style, r.settingsNotice, margin, afterWarn+56, right-margin, 2)
	}

	cancelState := buttonPressState(pressed == accountModalCancel)
	confirmState := buttonPressState(pressed == accountModalConfirm)
	confirmLabel := word("Apagar dados", "Delete data", "Borrar datos")
	if r.wipePending.hasWarning() {
		confirmLabel = word("Apagar mesmo assim", "Delete anyway", "Borrar de todos modos")
	}
	if busy {
		cancelState, confirmState = buttonDisabled, buttonDisabled
		confirmLabel = word("Apagando…", "Deleting…", "Borrando…")
	}
	confirmFace := style.action
	if measure(confirmFace, confirmLabel) > accountModalConfirm.Dx()-32 {
		confirmFace = style.ui
	}
	centeredButtonState(canvas, style.ui, accountModalCancel, labels.cancel, cancelState)
	primaryButtonState(canvas, confirmFace, accountModalConfirm, confirmLabel, confirmState)
}

func (r *reader) openDisconnectAccount(ctx context.Context) error {
	r.unpairWipeData = false
	r.accountDataCleaned = false
	return r.selectSettings(ctx, settingsDisconnectAccount, accountDisconnect)
}

func (r *reader) openWipeLocalData(ctx context.Context) error {
	if !r.canOpenLocalWipe() {
		return nil
	}
	if err := r.confirmSetting(ctx, accountWipeButton); err != nil {
		return err
	}
	r.accountDataCleaned = false
	r.wipePending = r.flushAndCountPendingUploads()
	r.settings, r.settingsNotice = settingsWipeLocalData, ""
	return r.show(ctx, false)
}

func (r *reader) touchWipeLocalData(ctx context.Context, point image.Point) error {
	if r.wipeWork != nil {
		return nil
	}
	if point.In(accountModalCancel) {
		return r.selectSettings(ctx, settingsAutoSync, accountModalCancel)
	}
	if !point.In(accountModalConfirm) {
		return nil
	}
	if err := r.confirmSetting(ctx, accountModalConfirm); err != nil {
		return err
	}
	if r.accountDevice().Token != "" {
		r.settings = settingsAutoSync
		return r.show(ctx, false)
	}
	hadWarning := r.wipePending.hasWarning()
	latest := r.flushAndCountPendingUploads()
	if latest.count > r.wipePending.count || (!hadWarning && latest.hasWarning()) {
		r.wipePending = latest
		return r.show(ctx, false)
	}
	r.wipePending = latest
	dataDir := r.data
	protectedPaths := r.protectedBookPaths()
	statePath := r.statePathForWipe()
	if _, native := r.panel.(regionDisplay); !native {
		return r.finishLocalWipe(ctx, accountWipeResult{err: wipeDeviceReadingData(dataDir, statePath, protectedPaths...)}, true)
	}
	results := make(chan accountWipeResult, 1)
	r.wipeWork = results
	if err := r.show(ctx, false); err != nil {
		r.wipeWork = nil
		return err
	}
	go func() {
		results <- accountWipeResult{err: wipeDeviceReadingData(dataDir, statePath, protectedPaths...)}
	}()
	return nil
}

func (r *reader) finishLocalWipe(ctx context.Context, result accountWipeResult, redraw bool) error {
	r.wipeWork = nil
	r.resetInMemoryReadingData()
	if result.err != nil {
		r.wipeIncomplete = true
		r.settingsNotice = r.pairingText(
			"Não foi possível apagar todos os dados de leitura. Tente novamente.",
			"Could not delete all reading data. Try again.",
			"No se pudieron borrar todos los datos de lectura. Inténtalo de nuevo.",
		)
		if redraw {
			return r.show(ctx, false)
		}
		return nil
	}
	r.wipeIncomplete = false
	r.settings = settingsAutoSync
	r.accountDataCleaned = true
	r.settingsNotice = r.wipeCleanedNoticeText()
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}
