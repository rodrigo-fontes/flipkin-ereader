package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type readingGuide uint8

const (
	guideNone readingGuide = iota
	guideMentions
	guideGlossary

	guidePerScreen = 4
	guideLimit     = 12
)

var (
	guideMentionsTab = image.Rect(margin, 210, width/2-10, 322)
	guideGlossaryTab = image.Rect(width/2+10, 210, right, 322)
)

type guideEntry struct {
	title, text string
}

func (r *reader) guideLabel() string {
	return r.pairingText("Contexto", "Context", "Contexto")
}

func (r *reader) openReadingGuide(ctx context.Context, mode readingGuide) error {
	volume, current, draft := r.book, r.pages[r.current], r.highlightDraft
	r.dictionary = dictionaryView{guide: mode, word: draft.word}
	if mode == guideGlossary {
		dir, languages := r.dictionarySource()
		r.dictionary.filename = filepath.Join("dicionarios", languages[0]+".tsv")
		return r.startLocalLookup(ctx, func(ctx context.Context) dictionaryResult {
			entries, err := pageGlossary(ctx, volume.chapters[current.chapter], current, installedDictionaries(dir, languages))
			return dictionaryResult{entries: entries, err: err}
		})
	}
	sectionLabel := r.labels.section
	return r.startLocalLookup(ctx, func(ctx context.Context) dictionaryResult {
		entries := earlierMentions(ctx, volume, current.chapter, draft.wordAt, draft.word, sectionLabel)
		return dictionaryResult{entries: entries}
	})
}

// Keep the work of wrapping external definitions and unusually long tokens
// bounded. The full definition remains available in the dictionary.
func guideExcerpt(value string) string {
	n := 0
	for i := range value {
		if n == 160 {
			return value[:i] + "…"
		}
		n++
	}
	return value
}

func guideWord(raw string) string {
	return norm.NFC.String(strings.Trim(strings.ReplaceAll(raw, "\u00ad", ""), "-'’"))
}

// Walk backwards, clipping the source before extracting snippets. Even the
// final snippet cannot quote the rest of the sentence past the touched word.
func earlierMentions(ctx context.Context, volume *book, chapterIndex int, before anchor, word, sectionLabel string) []guideEntry {
	if word == "" || len(word) > 4*highlightMaxChars || !volume.chapters[chapterIndex].containsAnchor(before) {
		return nil
	}
	word = norm.NFC.String(word)
	var entries []guideEntry
	for i := chapterIndex; i >= 0; i-- {
		section := volume.chapters[i]
		last := len(section.paragraphs) - 1
		if i == chapterIndex {
			last = before.Paragraph
		}
		for p := last; p >= 0; p-- {
			text := section.paragraphs[p]
			if i == chapterIndex && p == last {
				text = text[:before.Byte]
			}
			end := len(text)
			for pos, scanned := end, 0; ; scanned++ {
				if scanned%1024 == 0 && ctx.Err() != nil {
					return nil
				}
				ch, size := utf8.DecodeLastRuneInString(text[:pos])
				if !selectionWordPart(ch) {
					if pos < end && end-pos <= 4*highlightMaxChars && strings.EqualFold(guideWord(text[pos:end]), word) {
						title := fmt.Sprintf(sectionLabel, i+1) + fmt.Sprintf(" · ¶ %d", p+1)
						entries = append(entries, guideEntry{title, searchSnippet(text, pos)})
						if len(entries) == guideLimit {
							return entries
						}
					}
					if pos == 0 {
						break
					}
					end = pos - size
				}
				pos -= size
			}
		}
	}
	return entries
}

// Use source spans, not the painted lines (which may contain layout hyphens).
// A word broken across lines belongs to this page only if both ends are visible.
func pageGlossary(ctx context.Context, section chapter, current page, files []string) ([]guideEntry, error) {
	if len(files) == 0 {
		return nil, os.ErrNotExist
	}
	words := make(map[string]string)
	var ordered []string
	for rows := current.lines; len(rows) > 0; {
		start, end := rows[0].at, rows[0].sourceEnd
		rows = rows[1:]
		for len(rows) > 0 && rows[0].at.Paragraph == start.Paragraph {
			end = rows[0].sourceEnd
			rows = rows[1:]
		}
		if !section.containsAnchor(start) || end <= start.Byte {
			continue
		}
		text := section.paragraphs[start.Paragraph]
		visible := text[start.Byte:end]
		prev, _ := utf8.DecodeLastRuneInString(text[:start.Byte])
		next, _ := utf8.DecodeRuneInString(text[end:])
		if selectionWordPart(prev) {
			visible = strings.TrimLeftFunc(visible, selectionWordPart)
		}
		if selectionWordPart(next) {
			visible = strings.TrimRightFunc(visible, selectionWordPart)
		}
		for raw := range strings.FieldsFuncSeq(visible, func(ch rune) bool { return !selectionWordPart(ch) }) {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			word := guideWord(raw)
			key := strings.ToLower(word)
			if _, exists := words[key]; word != "" && !exists {
				words[key] = word
				ordered = append(ordered, key)
			}
		}
	}
	// A single pass per TSV, regardless of the number of distinct words.
	definitions := make(map[string]string)
	for _, filename := range files {
		err := scanDictionary(ctx, filename, func(headword, definition string) {
			key := strings.ToLower(headword)
			if _, ok := words[key]; ok && definitions[key] == "" {
				definitions[key] = guideExcerpt(definition)
			}
		})
		if err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(ordered, func(a, b string) int { return utf8.RuneCountInString(b) - utf8.RuneCountInString(a) })
	var entries []guideEntry
	for _, key := range ordered {
		if definition := definitions[key]; definition != "" {
			entries = append(entries, guideEntry{guideExcerpt(words[key]), definition})
			if len(entries) == guideLimit {
				break
			}
		}
	}
	return entries, nil
}

func (r *reader) readingGuideCanvas() *image.Gray {
	canvas, style, view := blank(), r.style, &r.dictionary
	text := r.pairingText
	paintSettingsHeader(canvas, style, r.guideLabel())
	paintTextChoice(canvas, style, guideMentionsTab, text("Menções anteriores", "Earlier mentions", "Menciones anteriores"), view.guide == guideMentions, image.Rectangle{})
	paintTextChoice(canvas, style, guideGlossaryTab, text("Glossário da página", "Page glossary", "Glosario de la página"), view.guide == guideGlossary, image.Rectangle{})
	subtitle := fmt.Sprintf(text("“%s” · até %d menções mais recentes", "“%s” · up to %d latest mentions", "“%s” · hasta %d menciones recientes"), guideExcerpt(view.word), guideLimit)
	if view.guide == guideGlossary {
		subtitle = fmt.Sprintf(text("Até %d palavras mais longas com definição local", "Up to %d longest words with a local definition", "Hasta %d palabras más largas con definición local"), guideLimit)
	}
	write(canvas, style.settingsDetail, margin, 377, ellipsis(style.settingsDetail, subtitle, right-margin), muted)
	notice := view.notice
	if r.dictionaryWork != nil {
		notice = text("Procurando…", "Looking up…", "Buscando…")
	}
	paintSettingsText(canvas, style, notice, margin, 468, right-margin)
	start := view.page * guidePerScreen
	for i, entry := range view.entries[start:min(start+guidePerScreen, len(view.entries))] {
		top := 410 + 246*i
		write(canvas, style.ui, margin, top+45, ellipsis(style.ui, entry.title, right-margin), ink)
		rows := wrap(style.detail, entry.text, right-margin)
		for j, line := range rows[:min(3, len(rows))] {
			value := line.text
			if j == 2 && len(rows) > 3 {
				value = ellipsis(style.detail, value+"…", right-margin)
			}
			write(canvas, style.detail, margin, top+104+j*50, value, ink)
		}
		rect(canvas, image.Rect(margin, top+232, right, top+234), rule)
	}
	footer(canvas, style, text("Voltar ao trecho", "Back to selection", "Volver al texto"), false)
	if view.page > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, false)
	}
	if start+guidePerScreen < len(view.entries) {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, false)
	}
	if pages := (len(view.entries) + guidePerScreen - 1) / guidePerScreen; pages > 1 {
		label := fmt.Sprintf("%d / %d", view.page+1, pages)
		write(canvas, style.settingsDetail, right-measure(style.settingsDetail, label), 1440, label, muted)
	}
	return canvas
}
