package corpus

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

const (
	allowedPunctuation = " .,:;?!-()"
	allowedDigits      = "0123456789"
	russianAlphabet    = "абвгдеёжзийклмнопрстуфхцчшщъыьэюя"
)

func TestSentencesAreWellFormed(t *testing.T) {
	t.Parallel()

	seen := make(map[string]struct{})
	endings := make(map[rune]bool)
	punctuation := make(map[rune]bool)

	for _, sentence := range Sentences() {
		if _, exists := seen[sentence]; exists {
			t.Fatalf("duplicate sentence: %q", sentence)
		}

		seen[sentence] = struct{}{}

		if !utf8.ValidString(sentence) {
			t.Fatalf("sentence is not valid UTF-8: %q", sentence)
		}

		runes := []rune(sentence)
		if len(runes) < 25 || len(runes) > 110 {
			t.Errorf("sentence length %d is outside [25, 110]: %q", len(runes), sentence)
		}

		if strings.TrimSpace(sentence) != sentence {
			t.Errorf("sentence has leading or trailing spaces: %q", sentence)
		}

		if strings.Contains(sentence, "  ") {
			t.Errorf("sentence has double spaces: %q", sentence)
		}

		if !unicode.IsUpper(runes[0]) {
			t.Errorf("sentence must start with an uppercase letter: %q", sentence)
		}

		if !strings.ContainsRune(".!?", runes[len(runes)-1]) {
			t.Errorf("sentence must end with ., ! or ?: %q", sentence)
		}

		endings[runes[len(runes)-1]] = true

		for _, r := range runes {
			switch {
			case unicode.Is(unicode.Cyrillic, r):
				if !strings.ContainsRune(russianAlphabet+strings.ToUpper(russianAlphabet), r) {
					t.Errorf("unexpected Cyrillic rune %q in %q", r, sentence)
				}
			case strings.ContainsRune(allowedPunctuation, r):
				punctuation[r] = true
			case strings.ContainsRune(allowedDigits, r):
			default:
				t.Errorf("character %q is not allowed in %q", r, sentence)
			}
		}
	}

	if len(seen) < 200 {
		t.Errorf("corpus is too small: %d sentences, want at least 200", len(seen))
	}

	for _, end := range []rune{'.', '!', '?'} {
		if !endings[end] {
			t.Errorf("corpus has no sentences ending with %q", end)
		}
	}

	for _, punct := range []rune{',', ':', ';', '-', '(', ')', '!'} {
		if !punctuation[punct] {
			t.Errorf("corpus never uses punctuation %q", punct)
		}
	}
}

func TestCorpusCoversEveryRussianLetter(t *testing.T) {
	t.Parallel()

	used := make(map[rune]bool)
	for _, sentence := range Sentences() {
		for _, r := range strings.ToLower(sentence) {
			used[r] = true
		}
	}

	for _, letter := range russianAlphabet {
		if !used[letter] {
			t.Errorf("letter %q is missing from the corpus", letter)
		}
	}

	if !used['ё'] {
		t.Error("the corpus must distinguish ё from е")
	}
}

func TestSentencesReturnsCopy(t *testing.T) {
	t.Parallel()

	first := Sentences()
	original := first[0]
	first[0] = "испорченное предложение."

	second := Sentences()
	if second[0] != original {
		t.Fatalf("Sentences returned shared storage: got %q, want %q", second[0], original)
	}
}
