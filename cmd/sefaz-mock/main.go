package main

import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/linces/sefaz-simulador/internal/server"
)

func main() {
	addr := flag.String("addr", ":8099", "HTTP/HTTPS listen address")
	defaultUF := flag.String("uf", "31", "Default cUF (e.g. 31=MG, 35=SP)")
	reqSig := flag.Bool("require-signature", false, "Reject NF-e XML missing <Signature> (cStat 297)")
	maxDist := flag.Int("max-dist-hits", 20, "Max NFeDistribuicaoDFe calls per CNPJ before simulating cStat 656")
	stateFile := flag.String("state-file", "", "Optional JSON file path to persist mock state across restarts")
	genCert := flag.Bool("generate-test-cert", false, "Generate an in-memory self-signed TLS cert (HTTPS without files; download PEM at /v1/test-cert.pem)")
	certFile := flag.String("cert", "", "Optional TLS server certificate PEM")
	keyFile := flag.String("key", "", "Optional TLS server key PEM")
	caFile := flag.String("ca", "", "Optional client CA PEM (enables mTLS when combined with -mtls)")
	mtls := flag.Bool("mtls", false, "Require client certificate (mTLS)")
	flag.Parse()

	var testCertPEM []byte
	var autoTLSCert tls.Certificate
	if *genCert {
		var err error
		autoTLSCert, testCertPEM, err = server.GenerateSelfSignedCert()
		if err != nil {
			log.Fatalf("generate self-signed cert: %v", err)
		}
	}

	handler := server.New(server.Config{
		RequireSignature: *reqSig,
		DefaultUF:        *defaultUF,
		MaxDistHits:      *maxDist,
		StateFile:        *stateFile,
		TestCertPEM:      testCertPEM,
	})

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	if *genCert {
		srv.TLSConfig = &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{autoTLSCert},
		}
		log.Printf("sefaz-simulador listening on https://%s (self-signed in-memory cert at /v1/test-cert.pem)", *addr)
		log.Fatal(srv.ListenAndServeTLS("", ""))
	}

	if *certFile != "" && *keyFile != "" {
		tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
		if *mtls {
			tlsCfg.ClientAuth = tls.RequireAndVerifyClientCert
			if *caFile != "" {
				pemBytes, err := os.ReadFile(*caFile)
				if err != nil {
					log.Fatalf("read CA file: %v", err)
				}
				pool := x509.NewCertPool()
				if !pool.AppendCertsFromPEM(pemBytes) {
					log.Fatalf("invalid CA PEM: %s", *caFile)
				}
				tlsCfg.ClientCAs = pool
			}
		}
		srv.TLSConfig = tlsCfg
		log.Printf("sefaz-simulador listening on https://%s (mtls=%v, requireSig=%v)", *addr, *mtls, *reqSig)
		log.Fatal(srv.ListenAndServeTLS(*certFile, *keyFile))
	}

	log.Printf("sefaz-simulador listening on http://%s (tpAmb=2, requireSig=%v)", *addr, *reqSig)
	log.Fatal(srv.ListenAndServe())
}
