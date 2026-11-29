// Package test contains the Go harness that validates the DNS answers
// served by the containerized CoreDNS instance.
//
// The query and validation helpers intentionally live in this non-test
// file because Go's coverage tooling only counts statements in regular
// source files - code in _test.go files is excluded from coverage.
package test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/miekg/dns"
)

const (
	containerPort = "1029"
	dnsServer     = "127.0.0.1:" + containerPort
	timeout       = 30 * time.Second
)

// TestRecord defines a DNS record to test
type TestRecord struct {
	Name     string
	Type     uint16
	Expected []string
	Desc     string
}

// checkContainer verifies the CoreDNS container is already running
func checkContainer(t *testing.T) {
	t.Helper()

	// Wait for the container to answer, with enough slack for a slow
	// CI runner to finish starting the DNS server. A response only
	// counts as ready when the query succeeds - a SERVFAIL during
	// startup is not readiness.
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	for {
		r, err := queryDNS("example.com", dns.TypeA)
		if err == nil && r.Rcode == dns.RcodeSuccess {
			return // Container is ready
		}

		select {
		case <-ctx.Done():
			t.Fatal("Container is not responding on port " + containerPort + ". Please start it with: just run_con")
		case <-time.After(500 * time.Millisecond):
			// wait for the next retry
		}
	}
}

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
