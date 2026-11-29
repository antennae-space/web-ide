package ai

import (
	"fmt"
	"unicode/utf8"

	"antennae.space/ide/lib/i18n"
	"antennae.space/ide/pod/assistant"
)

var transcriptByteOffset = map[string]any{
	"type": "integer", "minimum": 0,
	"description": "UTF-8 byte offset within the rendered window, default 0. Use the reported byte_offset with the same last, offset and tools.",
}

// Keep the data and the continuation note separate at a UTF-8 boundary.
// Concatenating the data from each page gives the complete rendered window.
func transcriptPage(text string, offset int) (string, error) {
	if offset < 0 || offset > len(text) || (offset < len(text) && !utf8.RuneStart(text[offset])) {
		return "", i18n.New("byte_offset must point to a UTF-8 boundary in the transcript window")
	}
	cut, truncated := delegationCut(text[offset:])
	if truncated {
		return cut + fmt.Sprintf("\n(report cut at 8 KiB · continue this window with byte_offset=%d)", offset+len(cut)), nil
	}
	return cut, nil
}

func transcriptExcerpt(text string, limit int) string {
	if limit > 0 {
		return assistant.Cut(text, limit)
	}
	return text
}
