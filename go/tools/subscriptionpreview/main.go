// Command subscriptionpreview renders the subscription page with sample data.
package main

import (
	"flag"
	"io"
	"os"

	"github.com/NlightN22/xray-p2p/go/internal/logging"
	"github.com/NlightN22/xray-p2p/go/internal/subscriptionpage"
)

func main() {
	language := flag.String("lang", "ru", "page language (ru|en)")
	output := flag.String("o", "", "output file (standard output when empty)")
	flag.Parse()
	var writer io.Writer = os.Stdout
	if *output != "" {
		file, err := os.Create(*output)
		if err != nil {
			logging.Error("create preview failed", "err", err)
			os.Exit(1)
		}
		defer file.Close()
		writer = file
	}
	if err := subscriptionpage.Render(writer, subscriptionpage.Page{
		Language:     *language,
		User:         "anna",
		Connection:   "vless://550e8400-e29b-41d4-a716-446655440000@vpn.example.com:8443?encryption=none&extra=%7B%22xmux%22%3A%7B%22maxConnections%22%3A1%2C%22hMaxRequestTimes%22%3A900%2C%22hMaxReusableSecs%22%3A1800%7D%7D&mode=stream-one&path=%2Fxp2p&security=tls&sni=vpn.example.com&type=xhttp#anna",
		Subscription: subscriptionpage.URL("vpn.example.com", 31944, "k7Qm2xV9sample-token-not-a-secret0"),
	}); err != nil {
		logging.Error("render preview failed", "err", err)
		os.Exit(1)
	}
}
