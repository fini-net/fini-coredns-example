package test

import (
	"context"
	"testing"
	"time"

	"github.com/miekg/dns"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// timeout bounds how long checkContainer waits for the container
	// to answer, with slack for a slow CI runner to start CoreDNS.
	timeout = 30 * time.Second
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

	// A response only counts as ready when the query succeeds - a
	// SERVFAIL during startup is not readiness.
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// lastProblem holds the outcome of the most recent probe so the
	// failure message can distinguish "not running" (connection error)
	// from "running but misconfigured" (SERVFAIL and friends).
	var lastProblem string
	for {
		r, err := queryDNS("example.com", dns.TypeA)
		if err == nil && r.Rcode == dns.RcodeSuccess {
			return // Container is ready
		}
		if err != nil {
			lastProblem = err.Error()
		} else {
			lastProblem = "DNS rcode " + dns.RcodeToString[r.Rcode]
		}

		select {
		case <-ctx.Done():
			t.Fatalf("Container is not ready on port %s after %s (last attempt: %s). Please start it with: just run_con",
				containerPort, timeout, lastProblem)
		case <-time.After(500 * time.Millisecond):
			// wait for the next retry
		}
	}
}

// TestDNSRecords tests specific DNS records against the container
func TestDNSRecords(t *testing.T) {
	checkContainer(t)

	testRecords := []TestRecord{
		// example.com A records
		{
			Name:     "example.com",
			Type:     dns.TypeA,
			Expected: []string{"10.0.0.101"},
			Desc:     "example.com root A record",
		},
		{
			Name:     "server1.example.com",
			Type:     dns.TypeA,
			Expected: []string{"10.0.0.101"},
			Desc:     "server1.example.com A record",
		},
		{
			Name:     "ns0.example.com",
			Type:     dns.TypeA,
			Expected: []string{"10.0.0.10"},
			Desc:     "ns0.example.com A record",
		},
		// example.com CNAME records
		{
			Name:     "www.example.com",
			Type:     dns.TypeCNAME,
			Expected: []string{"server1.example.com"},
			Desc:     "www.example.com CNAME record",
		},
		{
			Name:     "ftp.example.com",
			Type:     dns.TypeCNAME,
			Expected: []string{"server1.example.com"},
			Desc:     "ftp.example.com CNAME record",
		},
		// example.com AAAA record
		{
			Name:     "server1.example.com",
			Type:     dns.TypeAAAA,
			Expected: []string{"fc00:abcd:ef01:2345:6789:123:4567:8901"},
			Desc:     "server1.example.com AAAA record",
		},
		// example.com TXT record
		{
			Name:     "server1.example.com",
			Type:     dns.TypeTXT,
			Expected: []string{"in the lab somewhere"},
			Desc:     "server1.example.com TXT record",
		},
		// example.org records
		{
			Name:     "example.org",
			Type:     dns.TypeA,
			Expected: []string{"10.1.0.11"},
			Desc:     "example.org root A record",
		},
		{
			Name:     "www.example.org",
			Type:     dns.TypeA,
			Expected: []string{"10.1.0.12"},
			Desc:     "www.example.org A record",
		},
		{
			Name:     "calendar.example.org",
			Type:     dns.TypeCNAME,
			Expected: []string{"ghs.googlehosted.com"},
			Desc:     "calendar.example.org CNAME record",
		},
	}

	for _, test := range testRecords {
		t.Run(test.Desc, func(t *testing.T) {
			// Query DNS
			r, err := queryDNS(test.Name, test.Type)
			require.NoError(t, err, "DNS query failed for %s", test.Name)
			require.NotNil(t, r, "No response received")
			require.Equal(t, dns.RcodeSuccess, r.Rcode, "DNS query returned error code")
			require.NotEmpty(t, r.Answer, "No answers received for %s", test.Name)

			// Extract answers
			answers := extractAnswers(r, test.Type)
			require.NotEmpty(t, answers, "Failed to extract answers from response")

			// Validate expected results
			for _, expected := range test.Expected {
				assert.Contains(t, answers, expected,
					"Expected answer %s not found in response %v", expected, answers)
			}
		})
	}
}

// TestContainerHealthCheck verifies the container is responding
func TestContainerHealthCheck(t *testing.T) {
	checkContainer(t)

	// Test basic connectivity with a simple query
	r, err := queryDNS("example.com", dns.TypeA)
	require.NoError(t, err, "Health check DNS query failed")
	require.NotNil(t, r, "No response received")
	require.Equal(t, dns.RcodeSuccess, r.Rcode, "DNS query returned error code")
}

// TestNSRecords tests NS records specifically
func TestNSRecords(t *testing.T) {
	checkContainer(t)

	expectedNS := []string{
		"ns0.example.com",
		"ns1.example.com",
		"ns2.example.com",
		"ns3.example.com",
	}

	r, err := queryDNS("example.com", dns.TypeNS)
	require.NoError(t, err, "NS query failed")
	require.Equal(t, dns.RcodeSuccess, r.Rcode)
	require.NotEmpty(t, r.Answer, "No NS records returned")

	answers := extractAnswers(r, dns.TypeNS)
	require.Len(t, answers, 4, "Expected 4 NS records")

	for _, expected := range expectedNS {
		assert.Contains(t, answers, expected, "Missing NS record: %s", expected)
	}
}

// TestMXRecords tests MX records for both domains
func TestMXRecords(t *testing.T) {
	checkContainer(t)

	testCases := []struct {
		domain   string
		expected []string
	}{
		{
			domain: "example.com",
			expected: []string{
				"10 mx0.example.com",
				"30 mx3.example.com",
				"40 mx4.example.com",
				"50 mx5.example.com",
				"60 mx6.example.com",
			},
		},
		{
			domain: "example.org",
			expected: []string{
				"1 aspmx.l.google.com",
				"5 alt1.aspmx.l.google.com",
				"5 alt2.aspmx.l.google.com",
				"10 alt3.aspmx.l.google.com",
				"10 alt4.aspmx.l.google.com",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.domain, func(t *testing.T) {
			r, err := queryDNS(tc.domain, dns.TypeMX)
			require.NoError(t, err, "MX query failed for %s", tc.domain)
			require.Equal(t, dns.RcodeSuccess, r.Rcode)
			require.NotEmpty(t, r.Answer, "No MX records returned for %s", tc.domain)

			answers := extractAnswers(r, dns.TypeMX)
			require.Len(t, answers, len(tc.expected),
				"Expected %d MX records for %s", len(tc.expected), tc.domain)

			for _, expected := range tc.expected {
				assert.Contains(t, answers, expected,
					"Missing MX record for %s: %s", tc.domain, expected)
			}
		})
	}
}
