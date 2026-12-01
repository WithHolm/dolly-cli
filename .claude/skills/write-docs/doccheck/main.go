// Command doccheck finds the mechanical problems of a markdown page: long sentences, words that the
// style does not allow, typographic punctuation, long lists of bold labels, and links to files that do
// not exist. It is the check of step 6 of the write-docs skill (../SKILL.md). It does not judge the
// text: a finding can stay when the page says why.
//
//	go run .claude/skills/write-docs/doccheck/main.go docs/mcp.md
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxStep        = 20 // words in a sentence of a numbered step
	maxDescription = 25 // words in any other sentence
	maxBoldLabels  = 5  // bullets in a row of the form "**Label.** text"
)

var (
	banned = regexp.MustCompile(`(?i)\b(simply|just|easily|obviously|of course|note that|please note|it is worth noting|in order to|basically|actually|seamless(ly)?|powerful|robust|leverage|utilize)\b`)
	// em-dash, en-dash, curly quotes, ellipsis, no-break space
	typographic = regexp.MustCompile("[—–“”‘’… ]")
	inlineCode  = regexp.MustCompile("`[^`]*`")
	link        = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	listItem    = regexp.MustCompile(`^\s*([-*+]|\d+\.)\s+`)
	stepItem    = regexp.MustCompile(`^\s*\d+\.\s+`)
	boldLabel   = regexp.MustCompile(`^\s*[-*+]\s+\*\*[^*]+\*\*`)
	sentenceEnd = regexp.MustCompile(`[.!?](\s+|$)`)
)

type finding struct {
	line int
	text string
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: doccheck <file.md>...")
		os.Exit(2)
	}
	total := 0
	for _, path := range os.Args[1:] {
		fs, err := check(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "doccheck:", err)
			os.Exit(2)
		}
		for _, f := range fs {
			fmt.Printf("%s:%d: %s\n", path, f.line, f.text)
		}
		total += len(fs)
	}
	if total > 0 {
		fmt.Printf("%d findings\n", total)
		os.Exit(1)
	}
}

// block is a paragraph or one list item: the text that sentences are counted in.
type block struct {
	line int
	text string
	step bool
}

func check(path string) ([]finding, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var out []finding
	var blocks []block
	var cur *block
	flush := func() {
		if cur != nil {
			blocks = append(blocks, *cur)
			cur = nil
		}
	}
	inFence, prevBlank, labels, labelStart := false, true, 0, 0

	sc := bufio.NewScanner(file)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	inFront := false // the front matter of a page of graph/docs: --- lines at the top
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if n == 1 && trimmed == "---" {
			inFront = true
			continue
		}
		if inFront {
			inFront = trimmed != "---"
			continue
		}

		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			flush()
			continue
		}
		if inFence {
			continue
		}
		// an indented code block: after a blank line, 4 spaces or a tab, and not inside a list item
		if (strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t")) && prevBlank && cur == nil {
			continue
		}

		if typographic.MatchString(line) {
			out = append(out, finding{n, "typographic punctuation: use - \" ' ..."})
		}
		for _, m := range link.FindAllStringSubmatch(line, -1) {
			if msg := checkLink(path, m[1]); msg != "" {
				out = append(out, finding{n, msg})
			}
		}

		if boldLabel.MatchString(line) {
			if labels == 0 {
				labelStart = n
			}
			labels++
		} else if listItem.MatchString(line) || (trimmed != "" && !strings.HasPrefix(line, " ")) {
			// another kind of bullet, or text that is not the rest of a bullet, ends the run (a blank line does not)
			labels = endLabels(&out, labels, labelStart)
		}

		prevBlank = trimmed == ""
		switch {
		case trimmed == "":
			flush()
		case strings.HasPrefix(trimmed, "#"), strings.HasPrefix(trimmed, "|"), strings.HasPrefix(trimmed, "<"):
			// a heading, a table row, or HTML: words only, no sentence length
			flush()
			checkWords(&out, n, trimmed)
		case listItem.MatchString(line):
			flush()
			cur = &block{line: n, text: listItem.ReplaceAllString(line, ""), step: stepItem.MatchString(line)}
		default:
			if cur == nil {
				cur = &block{line: n, text: trimmed}
			} else {
				cur.text += " " + trimmed
			}
		}
	}
	flush()
	endLabels(&out, labels, labelStart)
	if err := sc.Err(); err != nil {
		return nil, err
	}

	for _, b := range blocks {
		checkWords(&out, b.line, b.text)
		limit := maxDescription
		if b.step {
			limit = maxStep
		}
		text := inlineCode.ReplaceAllString(b.text, "code")
		text = link.ReplaceAllString(text, "]")
		for _, s := range sentences(text) {
			if w := len(strings.Fields(s)); w > limit {
				out = append(out, finding{b.line, fmt.Sprintf("sentence of %d words (at most %d): %q", w, limit, short(s))})
			}
		}
	}
	return out, nil
}

func endLabels(out *[]finding, labels, start int) int {
	if labels > maxBoldLabels {
		*out = append(*out, finding{start, fmt.Sprintf("%d bullets of the form **Label.** in a row (at most %d): use a table or headings", labels, maxBoldLabels)})
	}
	return 0
}

func checkWords(out *[]finding, line int, text string) {
	text = inlineCode.ReplaceAllString(text, "")
	for _, w := range banned.FindAllString(text, -1) {
		*out = append(*out, finding{line, fmt.Sprintf("word not allowed: %q", w)})
	}
}

func checkLink(page, target string) string {
	// /api/<page> is a page of the API reference (graph/docs/README.md), not a file
	if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "/api/") {
		return ""
	}
	target, _, _ = strings.Cut(target, "#")
	if _, err := os.Stat(filepath.Join(filepath.Dir(page), target)); err != nil {
		return fmt.Sprintf("link to a file that does not exist: %s", target)
	}
	return ""
}

func sentences(text string) []string {
	var out []string
	for _, s := range sentenceEnd.Split(text, -1) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func short(s string) string {
	if len(s) > 70 {
		return s[:67] + "..."
	}
	return s
}
