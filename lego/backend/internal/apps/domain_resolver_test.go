/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package apps

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

// zoneData is what a scripted nameserver holds, keyed as fakeDomainResolver is.
type zoneData struct {
	cnames    map[string]string
	addrs     map[string][]string
	refused   string // the name it answers SERVFAIL for
	truncated string // the name whose answer it cuts short
}

// serveDNS answers zone's names over UDP as a recursive nameserver does: an
// address question carries every CNAME hop before the addresses, a CNAME
// question only the name's own record. Before each answer to a CNAME question
// come two that answer another query. It returns the system resolver pointed at
// that nameserver.
func serveDNS(t *testing.T, zone zoneData) systemDomainResolver {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			var query dnsmessage.Message
			if query.Unpack(buf[:n]) != nil || len(query.Questions) != 1 {
				continue
			}
			reply := zone.answer(query.Questions[0])
			reply.ID = query.ID
			replies := []dnsmessage.Message{reply}
			if query.Questions[0].Type == dnsmessage.TypeCNAME {
				otherID, otherName := reply, reply
				otherID.ID++
				otherID.Answers = nil
				otherName.Questions = []dnsmessage.Question{{Name: dnsmessage.MustNewName("other.query."), Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET}}
				otherName.Answers = nil
				replies = []dnsmessage.Message{otherID, otherName, reply}
			}
			for _, reply := range replies {
				if packed, err := reply.Pack(); err == nil {
					_, _ = conn.WriteTo(packed, from)
				}
			}
		}
	}()
	server := conn.LocalAddr().String()
	return systemDomainResolver{
		Resolver: &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, server)
		}},
		nameservers: []string{server},
	}
}

func (z zoneData) answer(q dnsmessage.Question) dnsmessage.Message {
	reply := dnsmessage.Message{
		Header:    dnsmessage.Header{Response: true, RecursionDesired: true, RecursionAvailable: true},
		Questions: []dnsmessage.Question{q},
	}
	name := normalizeHostname(q.Name.String())
	switch name {
	case z.refused:
		reply.RCode = dnsmessage.RCodeServerFailure
		return reply
	case z.truncated:
		reply.Truncated = true
		return reply
	}
	add := func(owner string, kind dnsmessage.Type, body dnsmessage.ResourceBody) {
		reply.Answers = append(reply.Answers, dnsmessage.Resource{
			Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(owner + "."), Type: kind, Class: dnsmessage.ClassINET},
			Body:   body,
		})
	}
	for range maxCNAMEHops {
		target, ok := zoneEntry(z.cnames, name)
		if !ok {
			break
		}
		add(name, dnsmessage.TypeCNAME, &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName(target + ".")})
		if q.Type == dnsmessage.TypeCNAME {
			return reply
		}
		name = target
	}
	addrs, held := zoneEntry(z.addrs, name)
	for _, raw := range addrs {
		addr := netip.MustParseAddr(raw)
		switch {
		case addr.Is4() && q.Type == dnsmessage.TypeA:
			add(name, q.Type, &dnsmessage.AResource{A: addr.As4()})
		case addr.Is6() && q.Type == dnsmessage.TypeAAAA:
			add(name, q.Type, &dnsmessage.AAAAResource{AAAA: addr.As16()})
		}
	}
	if !held && len(reply.Answers) == 0 {
		reply.RCode = dnsmessage.RCodeNameError
	}
	return reply
}

// The predicate over a real nameserver: every record a customer may write for
// the service web, and what each proves for web and for another service, under
// each form the platform's own wildcard record takes. bex.co's is an A record.
func TestTrafficPredicateOverDNS(t *testing.T) {
	const web, other = "web.onbex.co", "other.onbex.co"
	const v4, v6 = "49.12.20.236", "2001:db8::236"
	type verdict struct{ points, cnames bool }
	yes, byAddress, no := verdict{true, true}, verdict{true, false}, verdict{}
	hosts := []struct {
		host       string
		web, other verdict
	}{
		{"www.example.com", yes, no},
		{"cname-apex.example", yes, no},
		{"shop.example.com", yes, no},
		{"anything.example.org", yes, no},
		{"deep.er.example.org", yes, no},
		{"anything.eu.example.org", yes, no},
		{"apex.example", byAddress, byAddress},
		{"www.apex.example", byAddress, byAddress},
		{"anything.addr.example", byAddress, byAddress},
		{"lb-name.example.com", byAddress, byAddress},
		{"stale6.example", no, no},
		{"proxied.example", no, no},
		{"missing.example", no, no},
	}
	for _, wildcard := range []struct {
		form   string
		cnames map[string]string // nil: *.onbex.co holds the addresses itself
		addrs  []string
	}{
		{"A", nil, []string{v4}},
		{"AAAA", nil, []string{v6}},
		{"A and AAAA", nil, []string{v4, v6}},
		{"CNAME", map[string]string{"*.onbex.co": "lb.cloud.example"}, []string{v4}},
		{"CNAME of two hops", map[string]string{"*.onbex.co": "edge.cloud.example", "edge.cloud.example": "lb.cloud.example"}, []string{v4, v6}},
	} {
		zone := zoneData{
			cnames: map[string]string{
				"www.example.com": web,
				// An apex whose DNS provider allows a CNAME there.
				"cname-apex.example": web,
				// Through a name of the customer's own.
				"shop.example.com": "alias.example.com", "alias.example.com": web,
				"*.example.org":       web,
				"*.eu.example.org":    "edge.example.org",
				"edge.example.org":    web,
				"www.apex.example":    "apex.example",
				"lb-name.example.com": "lb.cloud.example",
			},
			addrs: map[string][]string{
				// An apex A record, ALIAS, ANAME and flattening all answer so.
				"apex.example":    wildcard.addrs,
				"*.addr.example":  wildcard.addrs,
				"stale6.example":  append([]string{"2001:db8::bad"}, wildcard.addrs...),
				"proxied.example": {"104.21.62.201", "172.67.138.197"},
				// The load balancer's own name, which belongs to no service.
				"lb.cloud.example": wildcard.addrs,
			},
		}
		if wildcard.cnames == nil {
			zone.addrs["*.onbex.co"] = wildcard.addrs
		}
		maps.Copy(zone.cnames, wildcard.cnames)
		checker := systemDomainTrafficChecker{resolver: serveDNS(t, zone)}
		check := func(host, platformHost string, want verdict) {
			t.Helper()
			ctx := context.Background()
			got := verdict{checker.PointsAtService(ctx, host, platformHost), checker.CNAMEsToService(ctx, host, platformHost)}
			if got != want {
				t.Errorf("wildcard %s: %s for %s = %+v, want %+v", wildcard.form, host, platformHost, got, want)
			}
		}
		for _, tc := range hosts {
			check(tc.host, web, tc.web)
			check(tc.host, other, tc.other)
		}
	}
}

// Verify over a real nameserver, on a platform whose wildcard is an A record
// as bex.co's is: each record web's owner may write verifies the domain for
// web. For another workspace's service only an address record does.
func TestVerifyDomainOverDNS(t *testing.T) {
	resolver := serveDNS(t, zoneData{
		cnames: map[string]string{
			"www.example.com":  "web-x1.onbex.co",
			"www.apex.example": "apex.example",
			"shop.example.com": "alias.example.com", "alias.example.com": "web-x1.onbex.co",
			"*.example.org":                  "web-x1.onbex.co",
			"_acme-challenge.example.org":    "web-x1.acme.bexdns.example",
			"*.eu.example.org":               "edge.example.org",
			"edge.example.org":               "web-x1.onbex.co",
			"_acme-challenge.eu.example.org": "web-x1.acme.bexdns.example",
		},
		addrs: map[string][]string{"*.onbex.co": edge, "apex.example": edge},
	})
	for _, tc := range []struct{ host, web, theirs string }{
		{"apex.example", "verified", "verified"},
		{"www.apex.example", "verified", "verified"},
		{"www.example.com", "verified", "unverified"},
		{"shop.example.com", "verified", "unverified"},
		{"*.example.org", "verified", "unverified"},
		{"*.eu.example.org", "verified", "unverified"},
	} {
		for service, want := range map[string]string{"web": tc.web, "theirs": tc.theirs} {
			svc, _, _ := twoWorkspaceDomains("tea-b", resolver)
			ctx := context.Background()
			if _, err := svc.AddDomain(ctx, service, tc.host); err != nil {
				t.Fatalf("AddDomain(%s, %s): %v", service, tc.host, err)
			}
			view, err := svc.VerifyDomain(ctx, service, tc.host)
			if err != nil || view.VerificationStatus != want {
				t.Errorf("VerifyDomain(%s, %s) = %s, %v; want %s", service, tc.host, view.VerificationStatus, err, want)
			}
		}
	}
}

func TestOwnCNAME(t *testing.T) {
	resolver := serveDNS(t, zoneData{
		cnames:  map[string]string{"a.example.com": "b.example.com", "b.example.com": "c.example.com"},
		addrs:   map[string][]string{"c.example.com": {"49.12.20.236"}},
		refused: "broken.example.com", truncated: "cut.example.com",
	})
	for name, want := range map[string]string{
		"a.example.com":       "b.example.com.",
		"A.Example.com.":      "b.example.com.",
		"c.example.com":       "",
		"missing.example.com": "",
	} {
		if got, err := resolver.OwnCNAME(context.Background(), name); err != nil || got != want {
			t.Errorf("OwnCNAME(%s) = %q, %v; want %q", name, got, err, want)
		}
	}
	for _, name := range []string{"broken.example.com", "cut.example.com"} {
		if got, err := resolver.OwnCNAME(context.Background(), name); err == nil {
			t.Errorf("OwnCNAME(%s) = %q, want an error", name, got)
		}
	}
	// The next nameserver is asked when one does not answer.
	resolver.nameservers = append([]string{"127.0.0.1:1"}, resolver.nameservers...)
	if got, err := resolver.OwnCNAME(context.Background(), "a.example.com"); err != nil || got != "b.example.com." {
		t.Errorf("OwnCNAME past a dead nameserver = %q, %v", got, err)
	}
	resolver.nameservers = resolver.nameservers[:1]
	if got, err := resolver.OwnCNAME(context.Background(), "a.example.com"); err == nil {
		t.Errorf("OwnCNAME with no live nameserver = %q, want an error", got)
	}
}

func TestCNAMEChainIsBounded(t *testing.T) {
	cnames := map[string]string{"loop-a.example": "loop-b.example", "loop-b.example": "loop-a.example"}
	for i := range maxCNAMEHops + 1 {
		cnames[fmt.Sprintf("hop%d.example", i)] = fmt.Sprintf("hop%d.example", i+1)
	}
	resolver := fakeDomainResolver{cnames: cnames}
	chain, err := cnameChain(context.Background(), resolver, "hop1.example")
	if err != nil || len(chain) != maxCNAMEHops || chain[0] != "hop2.example" {
		t.Errorf("a chain of %d = %v, %v", maxCNAMEHops, chain, err)
	}
	for _, host := range []string{"hop0.example", "loop-a.example"} {
		if chain, err := cnameChain(context.Background(), resolver, host); err == nil {
			t.Errorf("cnameChain(%s) = %v, want it refused", host, chain)
		}
	}
}

// halfResolver answers addresses while one of its CNAME lookups fails.
type halfResolver struct {
	fakeDomainResolver
	lookupErr, hopErr error
}

func (r halfResolver) LookupCNAME(ctx context.Context, host string) (string, error) {
	if r.lookupErr != nil {
		return "", r.lookupErr
	}
	return r.fakeDomainResolver.LookupCNAME(ctx, host)
}

func (r halfResolver) OwnCNAME(ctx context.Context, name string) (string, error) {
	if r.hopErr != nil {
		return "", r.hopErr
	}
	return r.fakeDomainResolver.OwnCNAME(ctx, name)
}

// A chain that cannot be read leaves a domain unverified, whatever addresses
// it ends at. One that LookupCNAME alone decides needs no other read.
func TestUnreadableChainDoesNotVerify(t *testing.T) {
	const web = "web.onbex.co"
	servfail := errors.New("SERVFAIL")
	zone := fakeDomainResolver{
		cnames: map[string]string{"www.example.com": "alias.example.com", "direct.example.com": web},
		addrs:  map[string][]string{"www.example.com": edge, "apex.example": edge, web: edge},
	}
	for _, tc := range []struct {
		host     string
		resolver halfResolver
		want     bool
	}{
		{"www.example.com", halfResolver{zone, nil, nil}, true},
		{"www.example.com", halfResolver{zone, nil, servfail}, false},
		{"www.example.com", halfResolver{zone, servfail, nil}, false},
		{"apex.example", halfResolver{zone, servfail, nil}, false},
		{"apex.example", halfResolver{zone, nil, servfail}, true},
		{"direct.example.com", halfResolver{zone, nil, servfail}, true},
	} {
		checker := systemDomainTrafficChecker{resolver: tc.resolver}
		if got := checker.PointsAtService(context.Background(), tc.host, web); got != tc.want {
			t.Errorf("PointsAtService(%s) with lookup error %v and hop error %v = %v, want %v",
				tc.host, tc.resolver.lookupErr, tc.resolver.hopErr, got, tc.want)
		}
	}
}
