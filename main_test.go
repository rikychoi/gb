package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestGenerateWordLengthsAndPieces(t *testing.T) {
	tests := []struct {
		name   string
		input  []byte
		length int
	}{
		{name: "eight", input: bytes.Repeat([]byte{0}, 11), length: 8},
		{name: "nine", input: append([]byte{1}, bytes.Repeat([]byte{0}, 11)...), length: 9},
		{name: "ten", input: append([]byte{2}, bytes.Repeat([]byte{0}, 12)...), length: 10},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			word, err := generateWord(bytes.NewReader(test.input))
			if err != nil {
				t.Fatalf("generateWord() error = %v", err)
			}
			if got := utf8.RuneCountInString(word); got != test.length {
				t.Fatalf("generateWord() rune count = %d, want %d; word = %q", got, test.length, word)
			}
			if !canDecompose(word) {
				t.Fatalf("generateWord() = %q cannot be decomposed into allowed pieces", word)
			}
		})
	}
}

func TestGenerateWordAtomicPieceBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		want  string
	}{
		{name: "one code point pieces", input: bytes.Repeat([]byte{0}, 9), want: strings.Repeat("구", 8)},
		{name: "two code point pieces", input: []byte{0, 9, 9, 9, 9}, want: strings.Repeat("부기", 4)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			word, err := generateWord(bytes.NewReader(test.input))
			if err != nil {
				t.Fatalf("generateWord() error = %v", err)
			}
			if word != test.want {
				t.Fatalf("generateWord() = %q, want %q", word, test.want)
			}
		})
	}
}

func TestGenerateWordRandomError(t *testing.T) {
	wantErr := errors.New("random unavailable")
	_, err := generateWord(errorReader{err: wantErr})
	if !errors.Is(err, wantErr) {
		t.Fatalf("generateWord() error = %v, want wrapped %v", err, wantErr)
	}
}

func TestHandler(t *testing.T) {
	const generatedWord = "구흐허ㅅㅡ픋하묵"
	tests := []struct {
		name         string
		method       string
		path         string
		status       int
		bodyContains string
		allow        string
	}{
		{name: "get root", method: http.MethodGet, path: "/", status: http.StatusOK, bodyContains: "생성하기"},
		{name: "post generate", method: http.MethodPost, path: "/generate", status: http.StatusOK, bodyContains: generatedWord},
		{name: "post root rejected", method: http.MethodPost, path: "/", status: http.StatusMethodNotAllowed, allow: http.MethodGet},
		{name: "get generate rejected", method: http.MethodGet, path: "/generate", status: http.StatusMethodNotAllowed, allow: http.MethodPost},
		{name: "unknown path", method: http.MethodGet, path: "/missing", status: http.StatusNotFound},
	}

	handler := newHandler(func() (string, error) {
		return generatedWord, nil
	})
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if test.bodyContains != "" && !strings.Contains(response.Body.String(), test.bodyContains) {
				t.Fatalf("body does not contain %q: %q", test.bodyContains, response.Body.String())
			}
			if got := response.Header().Get("Allow"); got != test.allow {
				t.Fatalf("Allow header = %q, want %q", got, test.allow)
			}
		})
	}
}

func TestHandlerGenerationError(t *testing.T) {
	handler := newHandler(func() (string, error) {
		return "", errors.New("sensitive internal detail")
	})
	request := httptest.NewRequest(http.MethodPost, "/generate", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	if strings.Contains(response.Body.String(), "sensitive internal detail") {
		t.Fatalf("response leaks generation error: %q", response.Body.String())
	}
}

func TestListenAddress(t *testing.T) {
	tests := []struct {
		name    string
		port    string
		want    string
		wantErr bool
	}{
		{name: "default", port: "", want: ":8080"},
		{name: "minimum", port: "1", want: ":1"},
		{name: "maximum", port: "65535", want: ":65535"},
		{name: "leading zeroes", port: "08080", want: ":8080"},
		{name: "zero", port: "0", wantErr: true},
		{name: "too large", port: "65536", wantErr: true},
		{name: "negative", port: "-1", wantErr: true},
		{name: "plus sign", port: "+80", wantErr: true},
		{name: "spaces", port: " 80", wantErr: true},
		{name: "letters", port: "http", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := listenAddress(test.port)
			if test.wantErr {
				if err == nil {
					t.Fatalf("listenAddress(%q) = %q, want error", test.port, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("listenAddress(%q) error = %v", test.port, err)
			}
			if got != test.want {
				t.Fatalf("listenAddress(%q) = %q, want %q", test.port, got, test.want)
			}
		})
	}
}

func canDecompose(word string) bool {
	pieces := []string{"구", "흐", "허", "ㅅ", "ㅡ", "픋", "하", "묵", "북", "부기", "주기", "그", "긋"}
	if word == "" {
		return true
	}
	for _, piece := range pieces {
		if strings.HasPrefix(word, piece) && canDecompose(strings.TrimPrefix(word, piece)) {
			return true
		}
	}
	return false
}

type errorReader struct {
	err error
}

func (r errorReader) Read([]byte) (int, error) {
	return 0, r.err
}

var _ io.Reader = errorReader{}
