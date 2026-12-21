package main

import (
	_ "embed"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

//go:embed recursos/hyph-pt.tex
var portuguesePatterns string

//go:embed recursos/hyph-en-us.tex
var englishPatterns string

//go:embed recursos/hyph-es.tex
var spanishPatterns string

type hyphenNode struct {
	children map[rune]*hyphenNode
	weights  []byte
}

type hyphenDictionary struct {
	root              *hyphenNode
	leftMin, rightMin int
	exceptions        map[string][]int
}

var hyphenDictionaries = map[string]func() *hyphenDictionary{
	"pt": sync.OnceValue(func() *hyphenDictionary { return loadHyphenDictionary(portuguesePatterns, 2, 3) }),
	"en": sync.OnceValue(func() *hyphenDictionary { return loadHyphenDictionary(englishPatterns, 2, 3) }),
	"es": sync.OnceValue(func() *hyphenDictionary { return loadHyphenDictionary(spanishPatterns, 2, 2) }),
}

func hyphenFields(data, command string) []string {
	_, body, _ := strings.Cut(data, "\\"+command+"{")
	body, _, _ = strings.Cut(body, "}")
	var fields []string
	for _, line := range strings.Split(body, "\n") {
		entry, _, _ := strings.Cut(line, "%")
		fields = append(fields, strings.Fields(entry)...)
	}
	return fields
}

func loadHyphenDictionary(patterns string, leftMin, rightMin int) *hyphenDictionary {
	root := &hyphenNode{}
	for _, pattern := range hyphenFields(patterns, "patterns") {
		node := root
		weights := []byte{0}
		for _, character := range pattern {
			if character >= '0' && character <= '9' {
				weights[len(weights)-1] = byte(character - '0')
				continue
			}
			if node.children == nil {
				node.children = make(map[rune]*hyphenNode)
			}
			if node.children[character] == nil {
				node.children[character] = &hyphenNode{}
			}
			node = node.children[character]
			weights = append(weights, 0)
		}
		node.weights = weights
	}
	exceptions := make(map[string][]int)
	for _, entry := range hyphenFields(patterns, "hyphenation") {
		parts := strings.Split(entry, "-")
		offset := 0
		var cuts []int
		for _, part := range parts[:len(parts)-1] {
			offset += len(part)
			cuts = append(cuts, offset)
		}
		exceptions[strings.Join(parts, "")] = cuts
	}
	return &hyphenDictionary{root, leftMin, rightMin, exceptions}
}

func (d *hyphenDictionary) breaks(word string) []int {
	const maxLetters = 100
	leftMin, rightMin := d.leftMin, d.rightMin
	if cuts, exists := d.exceptions[strings.ToLower(word)]; exists {
		return cuts
	}
	length := utf8.RuneCountInString(word)
	if length < leftMin+rightMin || length > maxLetters {
		return nil
	}
	var letters [maxLetters + 2]rune
	var offsets [maxLetters + 2]int
	count := 1
	letters[0] = '.'
	for offset, character := range word {
		if !unicode.IsLetter(character) {
			return nil
		}
		letters[count], offsets[count] = unicode.ToLower(character), offset
		count++
	}
	letters[count] = '.'
	var weights [maxLetters + 3]byte
	root := d.root
	for i := range count + 1 {
		node := root
		for j := i; j <= count; j++ {
			node = node.children[letters[j]]
			if node == nil {
				break
			}
			for k, weight := range node.weights {
				weights[i+k] = max(weights[i+k], weight)
			}
		}
	}
	var breaks []int
	for i := 1 + leftMin; i <= count-rightMin; i++ {
		if weights[i]%2 == 1 {
			breaks = append(breaks, offsets[i])
		}
	}
	return breaks
}

func (b *book) hyphenation(section chapter, options readingOptions) *hyphenDictionary {
	if options.NoHyphenation {
		return nil
	}
	language := section.language
	if language == "" {
		language = b.language
	}
	language, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(language)), "-")
	if load := hyphenDictionaries[language]; load != nil {
		return load()
	}
	return nil
}

func (d *hyphenDictionary) fitBreak(face font.Face, text string, start, word, overflow int, width, spaceDelta fixed.Int26_6) int {
	if start == word && start > 0 {
		prev, _ := utf8.DecodeLastRuneInString(text[:start])
		if unicode.IsLetter(prev) {
			return -1
		}
	}
	token, _, _ := strings.Cut(text[word:], " ")
	letters := strings.TrimFunc(token, unicode.IsPunct)
	word += strings.Index(token, letters)
	breaks := d.breaks(letters)
	for i := len(breaks) - 1; i >= 0; i-- {
		at := word + breaks[i]
		if at > overflow {
			continue
		}
		prefix := strings.ReplaceAll(text[start:at], "\u00ad", "")
		measured := font.MeasureString(face, prefix+"-") + fixed.Int26_6(strings.Count(prefix, " "))*spaceDelta
		if measured <= width {
			return at
		}
	}
	return -1
}
