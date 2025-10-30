package main

import (
	"bufio"
	"flag"
	"github.com/miekg/dns"
	"log"
	"os"
	"strings"
)

var (
	listenAddr    = flag.String("listen", ":53", "Address to listen on")
	zone          = flag.String("zone", "example.com", "Authoritative zone")
	challengeFile = flag.String("challenge-file", "/tmp/acme_challenge.txt", "Path to ACME challenge file")
	ttl           = flag.Int("ttl", 300, "TTL for records")
	noLog         = flag.Bool("no-log", false, "Disable logging")
)

func main() {
	if *noLog {
		log.SetFlags(0)
	} else {
		log.SetFlags(log.Lshortfile)
	}
	flag.Parse()

	dns.HandleFunc(*zone, handleDNSRequest)
	serverUDP := &dns.Server{Addr: *listenAddr, Net: "udp"}
	serverTCP := &dns.Server{Addr: *listenAddr, Net: "tcp"}
	log.Printf("DNS server listening on %s for zone %s", *listenAddr, *zone)

	go func() {
		err := serverUDP.ListenAndServe()
		if err != nil {
			log.Fatalf("Failed to start DNS server (UDP): %s\n", err.Error())
		}
	}()
	go func() {
		err := serverTCP.ListenAndServe()
		if err != nil {
			log.Fatalf("Failed to start DNS server (TCP): %s\n", err.Error())
		}
	}()
	select {}
}

func handleDNSRequest(w dns.ResponseWriter, r *dns.Msg) {
	m := new(dns.Msg)
	m.SetReply(r)
	m.Compress = false

	switch r.Opcode {
	case dns.OpcodeQuery:
		for _, q := range m.Question {
			queryLowerCase := strings.ToLower(q.Name)
			queryDomain := strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(q.Name), "."), "_acme-challenge.")
			log.Printf("Received query [%s]: %s %s %s (%s)", w.RemoteAddr().String(), q.Name, dns.TypeToString[q.Qtype], dns.ClassToString[q.Qclass], queryDomain)

			if q.Qtype == dns.TypeTXT && strings.HasPrefix(queryLowerCase, "_acme-challenge.") && queryDomain == *zone {
				txtValues := getChallengeContent()
				if len(txtValues) != 0 {
					for _, txtValue := range txtValues {
						rr := new(dns.TXT)
						rr.Hdr = dns.RR_Header{Name: q.Name, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: uint32(*ttl)}
						rr.Txt = []string{txtValue}
						m.Answer = append(m.Answer, rr)
					}
					m.Authoritative = true
					m.Rcode = dns.RcodeSuccess
					log.Println("responding with:", txtValues)
				} else {
					m.Rcode = dns.RcodeServerFailure
				}
			} else if q.Qtype == dns.TypeNS && strings.HasPrefix(queryLowerCase, "_acme-challenge.") && queryDomain == *zone {
				rr := new(dns.NS)
				rr.Hdr = dns.RR_Header{Name: q.Name, Rrtype: dns.TypeNS, Class: dns.ClassINET, Ttl: uint32(*ttl)}
				rr.Ns = *zone + "."
				m.Answer = append(m.Answer, rr)
				m.Authoritative = true
				m.Rcode = dns.RcodeSuccess
			} else {
				m.Rcode = dns.RcodeNameError
			}
		}
	}

	err := w.WriteMsg(m)
	if err != nil {
		log.Println(err)
	}
}

func getChallengeContent() []string {
	result := make([]string, 0)
	file, err := os.Open(*challengeFile)
	if err != nil {
		log.Println("Error reading challenge file:", err)
		return result
	}
	defer func(file *os.File) {
		_ = file.Close()
	}(file)

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		result = append(result, line)
	}
	if err = scanner.Err(); err != nil {
		log.Println("Error reading challenge file:", err)
		return result
	}
	return result
}
