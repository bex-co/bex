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
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// domainResolver is the lookups the traffic predicate needs, seamed so a test
// can script DNS without a network.
type domainResolver interface {
	// LookupCNAME names one hop of host's CNAME chain, or host itself when it
	// has none. Of a longer chain it is no proof: Go's resolver answers the
	// first hop or the last, whichever of its queries returns first.
	LookupCNAME(ctx context.Context, host string) (string, error)
	LookupHost(ctx context.Context, host string) ([]string, error)
	// OwnCNAME is the target of name's own CNAME record, "" when it has none.
	OwnCNAME(ctx context.Context, name string) (string, error)
}

// maxCNAMEHops is well past the chains real zones have. It also ends a loop.
const maxCNAMEHops = 16

// cnameChain is every name host's CNAME records lead through, in order.
func cnameChain(ctx context.Context, resolver domainResolver, host string) ([]string, error) {
	var chain []string
	for name := host; len(chain) <= maxCNAMEHops; name = chain[len(chain)-1] {
		target, err := resolver.OwnCNAME(ctx, name)
		if err != nil {
			return nil, err
		}
		if target = normalizeHostname(target); target == "" {
			return chain, nil
		}
		chain = append(chain, target)
	}
	return nil, fmt.Errorf("the CNAME chain of %s is longer than %d", host, maxCNAMEHops)
}

// systemDomainResolver is Go's resolver and the one question it has no call
// for, a single name's CNAME record.
type systemDomainResolver struct {
	*net.Resolver
	nameservers []string // host:port; nil ⇒ /etc/resolv.conf's
}

const (
	cnameQueryAttempts = 2
	cnameQueryTimeout  = 2 * time.Second
	// cnameAnswerSize is the UDP answer Go's resolver asks for too.
	cnameAnswerSize = 1232
)

func (r systemDomainResolver) OwnCNAME(ctx context.Context, name string) (string, error) {
	servers := r.nameservers
	if servers == nil {
		var err error
		if servers, err = resolvConfNameservers(); err != nil {
			return "", err
		}
	}
	err := errors.New("no nameserver is configured")
	for range cnameQueryAttempts {
		for _, server := range servers {
			var target string
			if target, err = queryCNAME(ctx, server, name); err == nil {
				return target, nil
			}
		}
	}
	return "", err
}

func resolvConfNameservers() ([]string, error) {
	conf, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return nil, err
	}
	var servers []string
	for line := range strings.Lines(string(conf)) {
		if fields := strings.Fields(line); len(fields) > 1 && fields[0] == "nameserver" {
			servers = append(servers, net.JoinHostPort(fields[1], "53"))
		}
	}
	return servers, nil
}

// queryCNAME asks one recursive nameserver for name's CNAME record.
func queryCNAME(ctx context.Context, server, name string) (string, error) {
	qname, err := dnsmessage.NewName(normalizeHostname(name) + ".")
	if err != nil {
		return "", err
	}
	question := dnsmessage.Question{Name: qname, Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET}
	var idBytes [2]byte
	_, _ = rand.Read(idBytes[:]) // never fails
	id := binary.BigEndian.Uint16(idBytes[:])
	var edns dnsmessage.ResourceHeader
	if err := edns.SetEDNS0(cnameAnswerSize, dnsmessage.RCodeSuccess, false); err != nil {
		return "", err
	}
	query, err := (&dnsmessage.Message{
		Header:      dnsmessage.Header{ID: id, RecursionDesired: true},
		Questions:   []dnsmessage.Question{question},
		Additionals: []dnsmessage.Resource{{Header: edns, Body: &dnsmessage.OPTResource{}}},
	}).Pack()
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, cnameQueryTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "udp", server)
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close() }()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return "", err
	}
	if _, err := conn.Write(query); err != nil {
		return "", err
	}
	buf := make([]byte, cnameAnswerSize)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return "", err
		}
		// A datagram that does not answer this query is ignored, as Go's
		// resolver does, and the read goes on to the deadline.
		var parser dnsmessage.Parser
		header, err := parser.Start(buf[:n])
		if err != nil || !header.Response || header.ID != id {
			continue
		}
		asked, err := parser.AllQuestions()
		if err != nil || len(asked) != 1 || !sameQuestion(asked[0], question) {
			continue
		}
		return cnameAnswer(header, &parser, qname)
	}
}

func sameQuestion(a, b dnsmessage.Question) bool {
	return a.Type == b.Type && a.Class == b.Class && strings.EqualFold(a.Name.String(), b.Name.String())
}

func cnameAnswer(header dnsmessage.Header, parser *dnsmessage.Parser, name dnsmessage.Name) (string, error) {
	if header.RCode == dnsmessage.RCodeNameError {
		return "", nil
	}
	if header.RCode != dnsmessage.RCodeSuccess || header.Truncated {
		return "", fmt.Errorf("the nameserver answered %s", header.RCode)
	}
	answers, err := parser.AllAnswers()
	if err != nil {
		return "", err
	}
	for _, answer := range answers {
		if cname, ok := answer.Body.(*dnsmessage.CNAMEResource); ok && strings.EqualFold(answer.Header.Name.String(), name.String()) {
			return cname.CNAME.String(), nil
		}
	}
	return "", nil
}
