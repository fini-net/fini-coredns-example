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
	containerName = "coredns-test"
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

	// Check if container is running on the expected port
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			t.Fatal("Container is not responding on port " + containerPort + ". Please start it with: podman run -d --name corednstest -p 1029:53/udp fini-coredns-example")
		default:
			_, err := queryDNS("example.com", dns.TypeA)
			if err == nil {
				return // Container is ready
			}
			time.Sleep(500 * time.Millisecond)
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
