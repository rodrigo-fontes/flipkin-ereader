package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/go-mp3"
)

var (
	errAudioFile          = errors.New("faixa indisponível")
	errAudioPosition      = errors.New("posição de áudio indisponível")
	errAudioPositionReset = errors.New("posição fora da duração da faixa")
	errAudioRoute         = errors.New("saída A2DP indisponível")
	errAudioServer        = errors.New("PulseAudio indisponível")
	errHeadphones         = errors.New("não foi possível conectar o fone")
	errDiscovery          = errors.New("busca de fones indisponível")
)

type audioTrack struct {
	file, bookmark string
	position       time.Duration
}

func (t audioTrack) save(position time.Duration) error {
	dir := filepath.Dir(t.bookmark)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return errAudioPosition
	}
	err := writeAtomic(dir, t.bookmark, func(f *os.File) error {
		_, err := fmt.Fprintln(f, position.Milliseconds())
		return err
	})
	if err != nil {
		return errAudioPosition
	}
	return nil
}

// Não confunde a troca de arquivo com uma continuação da mesma gravação.
func trackBookmark(dir, file string, info os.FileInfo) string {
	id := fmt.Sprintf("%s\x00%d\x00%d", file, info.Size(), info.ModTime().UnixNano())
	return filepath.Join(dir, fmt.Sprintf("%x.ms", sha256.Sum256([]byte(id))))
}

func audioBookmarkPosition(path string) (time.Duration, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, errAudioPosition
	}
	defer f.Close()
	// O marcador é uma única linha de milissegundos, inclusive em faixas longas.
	b, err := io.ReadAll(io.LimitReader(f, 64))
	if err != nil || len(b) == 64 {
		return 0, errAudioPosition
	}
	ms, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil || ms < 0 || ms > int64((365*24*time.Hour)/time.Millisecond) {
		return 0, errAudioPosition
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// Arquivos avulsos e uma pasta por livro. Nunca abre links da unidade USB.
func audioTracks(ctx context.Context, dir, positions string) ([]audioTrack, error) {
	var tracks []audioTrack
	var warning error
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path == dir {
			if !entry.IsDir() {
				return errAudioFile
			}
			return nil
		}
		hidden := strings.HasPrefix(entry.Name(), ".")
		if entry.IsDir() {
			if hidden || filepath.Dir(path) != dir {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if hidden || !entry.Type().IsRegular() || ext != ".wav" && ext != ".mp3" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		t := audioTrack{file: name, bookmark: trackBookmark(positions, name, info)}
		t.position, err = audioBookmarkPosition(t.bookmark)
		if err != nil {
			// A posição de uma faixa não impede a descoberta das demais.
			warning = err
		}
		tracks = append(tracks, t)
		return nil
	})
	if errors.Is(err, os.ErrNotExist) && len(tracks) == 0 {
		return nil, nil
	}
	if err != nil {
		return tracks, err
	}
	return tracks, warning
}

type audioPCM struct {
	samples        io.ReadSeeker
	length         int64
	rate, channels int
}

func (p audioPCM) bytesPerSecond() int64 { return int64(p.rate * p.channels * 2) }
func (p audioPCM) offset(d time.Duration) int64 {
	return int64(d/time.Millisecond) * int64(p.rate) / 1000 * int64(p.channels*2)
}
func (p audioPCM) elapsed(n int64) time.Duration {
	return time.Duration(n*1000/p.bytesPerSecond()) * time.Millisecond
}

// Ignora blocos opcionais (inclusive LIST e JUNK), respeita o alinhamento de
// RIFF e nunca trata metadados após o bloco data como amostras de áudio.
func readWAV(f io.ReaderAt, size int64) (audioPCM, error) {
	var p audioPCM
	var buf [16]byte
	if _, err := f.ReadAt(buf[:12], 0); err != nil || string(buf[:4]) != "RIFF" || string(buf[8:12]) != "WAVE" {
		return p, errAudioFile
	}
	u32 := binary.LittleEndian.Uint32
	u16 := binary.LittleEndian.Uint16
	end := int64(u32(buf[4:])) + 8
	if end > size {
		return p, errAudioFile
	}
	for pos := int64(12); pos+8 <= end && pos < 16<<20; {
		if _, err := f.ReadAt(buf[:8], pos); err != nil {
			return p, errAudioFile
		}
		pos += 8
		n := int64(u32(buf[4:]))
		if pos+n > end {
			return p, errAudioFile
		}
		switch string(buf[:4]) {
		case "fmt ":
			if n < 16 {
				return p, errAudioFile
			}
			if _, err := f.ReadAt(buf[:], pos); err != nil {
				return p, errAudioFile
			}
			p.channels, p.rate = int(u16(buf[2:])), int(u32(buf[4:]))
			if u16(buf[:]) != 1 || u16(buf[14:]) != 16 || p.channels < 1 || p.channels > 2 || p.rate < 8000 || p.rate > 96000 || int(u16(buf[12:])) != 2*p.channels || int64(u32(buf[8:])) != p.bytesPerSecond() {
				return p, errAudioFile
			}
		case "data":
			if p.rate == 0 || n == 0 || n%int64(p.channels*2) != 0 {
				return p, errAudioFile
			}
			p.samples, p.length = io.NewSectionReader(f, pos, n), n
			return p, nil
		}
		pos += n + n%2
	}
	return p, errAudioFile
}

// O índice de quadros MP3 é construído pelo decodificador. Agrupa leituras
// pequenas e permite cancelar a indexação ao dormir ou entrar no USB.
type audioSource struct {
	ctx    context.Context
	file   io.ReadSeeker
	buffer *bufio.Reader
}

func (s *audioSource) Read(b []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.buffer.Read(b)
}
func (s *audioSource) Seek(n int64, whence int) (int64, error) {
	if whence == io.SeekCurrent {
		n -= int64(s.buffer.Buffered())
	}
	pos, err := s.file.Seek(n, whence)
	s.buffer.Reset(s.file)
	return pos, err
}

// Não prende a unidade USB enquanto o PulseAudio consome a fila.
type audioBlocks struct {
	ctx    context.Context
	dir    string
	track  audioTrack
	data   []byte
	offset int64
	size   int64
}

func (r *audioBlocks) ReadAt(b []byte, offset int64) (int, error) {
	n := 0
	for n < len(b) {
		if err := r.ctx.Err(); err != nil {
			return n, err
		}
		if offset < r.offset || offset >= r.offset+int64(len(r.data)) {
			if r.size > 0 && offset >= r.size {
				return n, io.EOF
			}
			f, err := os.OpenInRoot(r.dir, r.track.file)
			if err != nil {
				return n, errAudioFile
			}
			info, err := f.Stat()
			if err != nil || !info.Mode().IsRegular() || trackBookmark(filepath.Dir(r.track.bookmark), r.track.file, info) != r.track.bookmark {
				f.Close()
				return n, errAudioFile
			}
			r.size = info.Size()
			m, err := f.ReadAt(r.data[:cap(r.data)], offset)
			f.Close()
			if m == 0 || err != nil && err != io.EOF {
				return n, errAudioFile
			}
			r.offset, r.data = offset, r.data[:m]
		}
		count := copy(b[n:], r.data[offset-r.offset:])
		n += count
		offset += int64(count)
	}
	return n, nil
}

func decodeTrack(ctx context.Context, dir string, t audioTrack) (audioPCM, error) {
	f := &audioBlocks{ctx: ctx, dir: dir, track: t, data: make([]byte, 0, 128<<10)}
	if _, err := f.ReadAt(make([]byte, 1), 0); err != nil {
		return audioPCM{}, errAudioFile
	}
	size := f.size
	if strings.EqualFold(filepath.Ext(t.file), ".wav") {
		return readWAV(f, size)
	}
	// Limita a alocação de uma etiqueta ID3 antes de entregar o arquivo ao decoder.
	var tag [10]byte
	if _, err := f.ReadAt(tag[:], 0); err != nil {
		return audioPCM{}, errAudioFile
	}
	if string(tag[:3]) == "ID3" {
		n := 0
		for _, v := range tag[6:] {
			if v > 127 {
				return audioPCM{}, errAudioFile
			}
			n = n*128 + int(v)
		}
		if n > 8<<20 || int64(n)+10 >= size {
			return audioPCM{}, errAudioFile
		}
	}
	source := io.NewSectionReader(f, 0, size)
	d, err := mp3.NewDecoder(&audioSource{ctx, source, bufio.NewReaderSize(source, 16<<10)})
	if err != nil || d.Length() <= 0 {
		return audioPCM{}, errAudioFile
	}
	return audioPCM{d, d.Length(), d.SampleRate(), 2}, nil
}

type audioOutput func(context.Context, string, audioPCM, func(int64) error) error

func playTrack(ctx context.Context, dir string, t audioTrack, address string, output audioOutput, report func(time.Duration)) (err error) {
	// Uma faixa MP3 danificada não deve encerrar o processo que controla a tela.
	defer func() {
		if recover() != nil {
			err = errAudioFile
		}
	}()
	p, err := decodeTrack(ctx, dir, t)
	if err != nil {
		return err
	}
	start := p.offset(t.position)
	if start >= p.length {
		// A duração só é conhecida após a decodificação. Deixe a próxima
		// tentativa disponível sem iniciar a reprodução de surpresa.
		if err := t.save(0); err != nil {
			return err
		}
		report(0)
		return errAudioPositionReset
	}
	if start > 0 {
		if _, err = p.samples.Seek(start, io.SeekStart); err != nil {
			return errAudioFile
		}
	}
	p.length -= start
	last, position := t.position, t.position
	err = output(ctx, address, p, func(n int64) error {
		if n <= 0 || n > p.length {
			return errAudioRoute
		}
		position = max(position, p.elapsed(start+n))
		if position-last >= 10*time.Second {
			if err := t.save(position); err != nil {
				return err
			}
			last = position
		}
		report(position)
		return nil
	})
	if err == nil {
		position = 0
	}
	if position != last {
		if saveErr := t.save(position); saveErr != nil {
			return saveErr
		}
	}
	report(position)
	return err
}
