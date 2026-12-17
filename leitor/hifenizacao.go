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

type hyphenNode struct {
	children map[rune]*hyphenNode
	weights  []byte
}

var portugueseHyphenation = sync.OnceValue(func() *hyphenNode {
	root := &hyphenNode{}
	_, body, _ := strings.Cut(portuguesePatterns, "\\patterns{")
	body, _, _ = strings.Cut(body, "}")
	for _, pattern := range strings.Fields(body) {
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
	return root
})

func portugueseBreaks(word string) []int {
	// Apply the original exceptions before evaluating the patterns.
	switch strings.ToLower(word) {
	case "hardware", "software":
		return []int{4}
	}
	// Os mínimos vêm de hyphenmins em recursos/hyph-pt.tex.
	const leftMin, rightMin, maxLetters = 2, 3, 100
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
	root := portugueseHyphenation()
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

func (b *book) hyphenate(section chapter) bool {
	language := section.language
	if language == "" {
		language = b.language
	}
	language, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(language)), "-")
	return language == "pt"
}

func fitPortugueseBreak(face font.Face, text string, start, word, overflow int, width, spaceDelta fixed.Int26_6) int {
	if start == word && start > 0 {
		prev, _ := utf8.DecodeLastRuneInString(text[:start])
		if unicode.IsLetter(prev) {
			return -1
		}
	}
	token, _, _ := strings.Cut(text[word:], " ")
	letters := strings.TrimFunc(token, unicode.IsPunct)
	word += strings.Index(token, letters)
	breaks := portugueseBreaks(letters)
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
