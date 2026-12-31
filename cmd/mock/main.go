// Command mock accepts only the disposable credentials from the public example.
package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	heartbeat "github.com/Dog-Shit-Games/dsg-dayz-admin-spec"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "TCP address")
	cert := flag.String("cert", "", "TLS certificate chain file")
	key := flag.String("key", "", "TLS private key file")
	performance := flag.Bool("performance", false, "retain the latest optional server FPS sample for the mock registration")
	inventory := flag.Bool("inventory", false, "retain the current approved mod list for the mock registration")
	shutdown := flag.Bool("shutdown", false, "retain a mission finish indication on the latest mock snapshot")
	failures := flag.Int64("failures", 0, "number of accepted requests to fail before recovering")
	status := flag.Int("status", 503, "simulated failure status (429 or 503)")
	flag.Parse()

	host, _, err := net.SplitHostPort(*listen)
	if err != nil || (*cert == "") != (*key == "") || (*cert == "" && !net.ParseIP(host).IsLoopback()) {
		log.Fatal("provide both -cert and -key, or use a numeric loopback address for HTTP")
	}
	if *failures < 0 || (*status != 429 && *status != 503) {
		log.Fatal("use nonnegative -failures and -status 429 or 503")
	}
	var accepted atomic.Int64
	receiver := &heartbeat.Mock{
		AcceptPerformance: *performance,
		AcceptInventory:   *inventory,
		AcceptShutdown:    *shutdown,
		Observe:           func(outcome heartbeat.Outcome) { log.Print(outcome) },
		NextStatus: func() int {
			n := accepted.Add(1)
			code := http.StatusOK
			if n <= *failures {
				code = *status
			}
			log.Printf("valid heartbeat %d, returning %d", n, code)
			return code
		},
	}
	srv := &http.Server{
		Addr:           *listen,
		Handler:        receiver,
		ReadTimeout:    5 * time.Second,
		WriteTimeout:   5 * time.Second,
		IdleTimeout:    30 * time.Second,
		MaxHeaderBytes: 8192,
	}
	log.Printf("mock listening on %s", *listen)
	if *cert != "" {
		log.Fatal(srv.ListenAndServeTLS(*cert, *key))
	}
	log.Fatal(srv.ListenAndServe())
}
