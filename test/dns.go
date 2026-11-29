// Package test contains the Go harness that validates the DNS answers
// served by the containerized CoreDNS instance.
//
// The pure query/answer helpers intentionally live in this non-test
// file because Go's coverage tooling only counts statements in regular
// source files - code in _test.go files is excluded from coverage.
// Nothing here imports the testing package; test orchestration (like
// waiting for the container to come up) stays in dns_test.go.
package test

import (
	"fmt"
	"strings"
	"time"

	"github.com/miekg/dns"
)

const (
	containerPort = "1029"
	dnsServer     = "127.0.0.1:" + containerPort
)

// queryDNS performs a DNS query and returns the results
func queryDNS(name string, qtype uint16) (*dns.Msg, error) {
	c := new(dns.Client)
	c.Timeout = 5 * time.Second

	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), qtype)
	m.RecursionDesired = true

	r, _, err := c.Exchange(m, dnsServer)
	if err != nil {
		return nil, err
	}

	return r, nil
}

// extractAnswers extracts answer values from DNS response
func extractAnswers(r *dns.Msg, qtype uint16) []string {
	var answers []string
	for _, ans := range r.Answer {
		switch qtype {
		case dns.TypeA:
			if a, ok := ans.(*dns.A); ok {
				answers = append(answers, a.A.String())
			}
		case dns.TypeAAAA:
			if aaaa, ok := ans.(*dns.AAAA); ok {
				answers = append(answers, aaaa.AAAA.String())
			}
		case dns.TypeCNAME:
			if cname, ok := ans.(*dns.CNAME); ok {
				answers = append(answers, strings.TrimSuffix(cname.Target, "."))
			}
		case dns.TypeMX:
			if mx, ok := ans.(*dns.MX); ok {
				answers = append(answers, fmt.Sprintf("%d %s", mx.Preference,
					strings.TrimSuffix(mx.Mx, ".")))
			}
		case dns.TypeTXT:
			if txt, ok := ans.(*dns.TXT); ok {
				answers = append(answers, strings.Join(txt.Txt, ""))
			}
		case dns.TypeNS:
			if ns, ok := ans.(*dns.NS); ok {
				answers = append(answers, strings.TrimSuffix(ns.Ns, "."))
			}
		}
	}
	return answers
}
