package subscriptionpage

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed page.html
var pageSource string

var pageTemplate = template.Must(template.New("page").Parse(pageSource))

// Page is the data shown to one user.
type Page struct {
	Language     string
	User         string
	Connection   string
	Subscription string
}

type pageText struct{ Connection, Subscription, Copy, Copied string }

var pageTexts = map[string]pageText{
	"en": {Connection: "Connection", Subscription: "Subscription", Copy: "Copy", Copied: "Copied"},
	"ru": {Connection: "Подключение", Subscription: "Подписка", Copy: "Копировать", Copied: "Скопировано"},
}

type pageBlock struct {
	Title string
	Value string
	QR    template.HTML
}

// Render writes the self-contained page; it loads nothing from elsewhere.
func Render(w io.Writer, page Page) error {
	text, ok := pageTexts[page.Language]
	if !ok {
		page.Language, text = "en", pageTexts["en"]
	}
	blocks := make([]pageBlock, 0, 2)
	for _, item := range []struct{ title, value string }{
		{text.Connection, page.Connection},
		{text.Subscription, page.Subscription},
	} {
		code, err := qrSVG(item.value, item.title)
		if err != nil {
			return err
		}
		blocks = append(blocks, pageBlock{Title: item.title, Value: item.value, QR: code})
	}
	return pageTemplate.Execute(w, struct {
		Language, User string
		Text           pageText
		Blocks         []pageBlock
	}{page.Language, page.User, text, blocks})
}

func qrSVG(value, title string) (template.HTML, error) {
	code, err := qrcode.New(value, qrcode.Low)
	if err != nil {
		return "", fmt.Errorf("encode QR code: %w", err)
	}
	bitmap := code.Bitmap()
	var path strings.Builder
	for y, row := range bitmap {
		for x, dark := range row {
			if dark {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	return template.HTML(fmt.Sprintf(
		`<svg class="qr" viewBox="0 0 %d %d" role="img" aria-label="QR: %s" shape-rendering="crispEdges"><path d="%s"/></svg>`,
		len(bitmap), len(bitmap), template.HTMLEscapeString(title), path.String())), nil
}
