package knowledge

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestChunkTextKeepsBoundaryContext(t *testing.T) {
	input := strings.Repeat("áccra ", 450)
	chunks := chunkText(input)
	if len(chunks) < 2 {
		t.Fatalf("expected overlapping chunks, got %d", len(chunks))
	}
	for _, chunk := range chunks {
		if !utf8.ValidString(chunk) || utf8.RuneCountInString(chunk) > chunkRunes {
			t.Fatal("chunk exceeded the configured text limit")
		}
	}
	for _, chunk := range chunks[1:] {
		if !strings.HasPrefix(chunk, "áccra ") {
			t.Fatal("chunk started partway through a word")
		}
	}
	if bytes := chunkText(" \n\t "); len(bytes) != 0 {
		t.Fatal("whitespace-only text produced a chunk")
	}
}

func TestPDFExtractionOutputLimit(t *testing.T) {
	text := new(limitedText)
	if n, err := text.Write(
		[]byte(strings.Repeat("a", maxPDFTextBytes)),
	); n != maxPDFTextBytes ||
		err != nil {
		t.Fatalf("write below limit: %d, %v", n, err)
	}
	if _, err := text.Write([]byte("b")); !errors.Is(err, errPDFText) {
		t.Fatalf("expected PDF size limit error, got %v", err)
	}
}
