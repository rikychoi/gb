package main

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"html/template"
	"io"
	"log"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
)

const pageTemplate = `<!doctype html>
<html lang="ko">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>구북 단어 생성기</title>
  <style>
    :root { color-scheme: light; font-family: system-ui, sans-serif; }
    body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: #f4f1ea; color: #25231f; }
    main { box-sizing: border-box; width: min(92vw, 34rem); padding: 2.5rem; text-align: center; background: white; border-radius: 1.25rem; box-shadow: 0 1rem 3rem rgba(0, 0, 0, .08); }
    h1 { margin-top: 0; }
    .word { min-height: 1.5em; margin: 1.5rem 0; font-size: clamp(2rem, 10vw, 4rem); font-weight: 800; overflow-wrap: anywhere; }
    button { padding: .8rem 1.4rem; border: 0; border-radius: .7rem; background: #315b45; color: white; font: inherit; font-weight: 700; cursor: pointer; }
    button:hover { background: #244836; }
  </style>
</head>
<body>
  <main>
    <h1>구북 단어 생성기</h1>
    {{if .Word}}<div class="word">{{.Word}}</div>{{else}}<p>버튼을 눌러 새 단어를 만들어 보세요.</p>{{end}}
    <form method="post" action="/generate">
      <button type="submit">생성하기</button>
    </form>
  </main>
</body>
</html>`

type pageData struct {
	Word string
}

type webHandler struct {
	generate func() (string, error)
	template *template.Template
}

func generateWord(random io.Reader) (string, error) {
	pieces := [...]string{"구", "흐", "허", "ㅅ", "ㅡ", "픋", "하", "묵", "북", "부기", "주기", "그", "긋"}
	lengths := [...]int{1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 1, 1}

	lengthOffset, err := randomIndex(random, 3)
	if err != nil {
		return "", fmt.Errorf("choose word length: %w", err)
	}

	remaining := 8 + lengthOffset
	var word strings.Builder
	for remaining > 0 {
		candidateIndexes := make([]int, 0, len(pieces))
		for i, length := range lengths {
			if length <= remaining {
				candidateIndexes = append(candidateIndexes, i)
			}
		}

		candidate, err := randomIndex(random, len(candidateIndexes))
		if err != nil {
			return "", fmt.Errorf("choose word piece: %w", err)
		}
		pieceIndex := candidateIndexes[candidate]
		word.WriteString(pieces[pieceIndex])
		remaining -= lengths[pieceIndex]
	}

	return word.String(), nil
}

func randomIndex(random io.Reader, limit int) (int, error) {
	value, err := rand.Int(random, big.NewInt(int64(limit)))
	if err != nil {
		return 0, err
	}
	return int(value.Int64()), nil
}

func newHandler(generate func() (string, error)) http.Handler {
	return &webHandler{
		generate: generate,
		template: template.Must(template.New("page").Parse(pageTemplate)),
	}
}

func (h *webHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/":
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		h.render(w, "")
	case "/generate":
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}

		word, err := h.generate()
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		h.render(w, word)
	default:
		http.NotFound(w, r)
	}
}

func (h *webHandler) render(w http.ResponseWriter, word string) {
	var page bytes.Buffer
	if err := h.template.Execute(&page, pageData{Word: word}); err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(page.Bytes())
}

func listenAddress(port string) (string, error) {
	if port == "" {
		return ":8080", nil
	}
	for _, character := range port {
		if character < '0' || character > '9' {
			return "", fmt.Errorf("PORT must be a decimal number from 1 to 65535")
		}
	}

	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 {
		return "", fmt.Errorf("PORT must be a decimal number from 1 to 65535")
	}
	return ":" + strconv.Itoa(value), nil
}

func main() {
	address, err := listenAddress(os.Getenv("PORT"))
	if err != nil {
		log.Fatal(err)
	}

	handler := newHandler(func() (string, error) {
		return generateWord(rand.Reader)
	})
	log.Printf("listening on %s", address)
	if err := http.ListenAndServe(address, handler); err != nil {
		log.Fatal(err)
	}
}
