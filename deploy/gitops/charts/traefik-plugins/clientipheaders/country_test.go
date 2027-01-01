// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package bex_client_ip_headers

import (
	"bytes"
	"compress/gzip"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fixtureCountries is DB-IP's IP to Country Lite (https://db-ip.com, CC BY
// 4.0) in its own format, cut to the rows around a few known addresses
// (dbip-country-lite-2026-11). 8.8.235.255-46.3.255.255 is left out on
// purpose, a gap, and the IPv4 table ends early, at 198.51.100.255.
const fixtureCountries = `0.0.0.0,0.255.255.255,ZZ
1.0.0.0,1.0.0.255,AU
1.0.1.0,8.7.244.255,CN
8.7.245.0,8.8.235.255,US
46.4.0.0,46.5.255.255,DE
46.6.0.0,198.51.99.255,GB
198.51.100.0,198.51.100.255,ZZ
::,1fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff,ZZ
2000::,2001:1ff:ffff:ffff:ffff:ffff:ffff:ffff,US
2001:200::,2001:200:134:ffff:ffff:ffff:ffff:ffff,JP
2001:200:135::,2a01:4f7:ffff:ffff:ffff:ffff:ffff:ffff,NL
2a01:4f8::,2a01:4f8:fff2:6:ffff:ffff:ffff:ffff,DE
2a01:4f8:fff2:7::,ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff,ZZ
`

// w4/m687: CF-IPCountry is the client's ISO 3166-1 alpha-2 country, and XX
// wherever the table has none: DB-IP's ZZ, a gap, past its last range.
func TestCountryLookup(t *testing.T) {
	table, err := parseCountries(strings.NewReader(fixtureCountries))
	if err != nil {
		t.Fatal(err)
	}
	for ip, want := range map[string]string{
		"8.8.8.8":                             "US",
		"8.7.245.0":                           "US",
		"8.7.244.255":                         "CN",
		"46.4.0.1":                            "DE",
		"46.5.255.255":                        "DE",
		"46.6.0.0":                            "GB",
		"1.0.0.0":                             "AU",
		"0.0.0.1":                             "XX",
		"8.8.236.0":                           "XX", // the gap
		"46.3.255.255":                        "XX",
		"198.51.100.20":                       "XX", // ZZ
		"198.51.101.0":                        "XX", // after the last range
		"255.255.255.255":                     "XX",
		"2001:200::1":                         "JP",
		"2a01:4f8::1":                         "DE",
		"2a01:4f8:fff2:6:ffff:ffff:ffff:ffff": "DE",
		"2a01:4f8:fff2:7::":                   "XX",
		"2a01:4f7::1":                         "NL",
		"::1":                                 "XX",
		"::ffff:46.4.0.1":                     "DE", // v4-mapped reads as IPv4
	} {
		if got := table.lookup(net.ParseIP(ip)); got != want {
			t.Errorf("%s = %s, want %s", ip, got, want)
		}
	}
	setCountries(nil)
	if got := country(net.ParseIP("46.4.0.1")); got != "XX" {
		t.Errorf("with no table loaded 46.4.0.1 = %s, want XX", got)
	}
}

// A table the lookup cannot binary-search is refused whole, so the one
// already loaded stays.
func TestCountryTableRefusesABrokenFile(t *testing.T) {
	for name, csv := range map[string]string{
		"out of order":     "1.0.0.0,1.0.0.255,AU\n0.0.0.0,0.255.255.255,ZZ\n::,ffff::,ZZ\n",
		"overlapping":      "0.0.0.0,1.0.0.10,ZZ\n1.0.0.0,1.0.0.255,AU\n::,ffff::,ZZ\n",
		"end before start": "1.0.0.255,1.0.0.0,AU\n::,ffff::,ZZ\n",
		"past the end":     "0.0.0.0,255.255.255.255,ZZ\n1.0.0.0,1.0.0.255,AU\n::,ffff::,ZZ\n",
		"mixed families":   "0.0.0.0,::1,ZZ\n::,ffff::,ZZ\n",
		"not an address":   "0.0.0.0,1.2.3,ZZ\n::,ffff::,ZZ\n",
		"short line":       "0.0.0.0,1.0.0.0\n::,ffff::,ZZ\n",
		"no IPv6":          "0.0.0.0,255.255.255.255,ZZ\n",
		"no IPv4":          "::,ffff::,ZZ\n",
		"html":             "<html>moved</html>\n",
	} {
		if _, err := parseCountries(strings.NewReader(csv)); err == nil {
			t.Errorf("%s: parsed, want an error", name)
		}
	}
	table, err := parseCountries(strings.NewReader("0.0.0.0,1.0.0.0,de\n1.0.0.1,255.255.255.255,EUR\n::,ffff::,ZZ\n"))
	if err != nil {
		t.Fatal(err)
	}
	if a, b := table.lookup(net.ParseIP("0.0.0.1")), table.lookup(net.ParseIP("2.0.0.0")); a != "XX" || b != "XX" {
		t.Errorf("malformed codes read %s and %s, want XX", a, b)
	}
}

// A table past either bound, or one cut at the byte bound on a line's end,
// where what is left of it reads as a whole table, is refused, and the one
// loaded stays.
func TestCountryTableIsBounded(t *testing.T) {
	server := httptest.NewServer(&countryServer{months: map[string]bool{"2026-11": true}})
	t.Cleanup(server.Close)
	savedURL, savedTable, savedRanges := countryTableURL, maxCountryTable, maxCountryRanges
	countryTableURL = server.URL + "/dbip-country-lite-%s.csv.gz"
	t.Cleanup(func() {
		countryTableURL, maxCountryTable, maxCountryRanges = savedURL, savedTable, savedRanges
		setCountries(nil)
	})
	whole, lastLine := int64(len(fixtureCountries)), int64(strings.LastIndex(fixtureCountries[:len(fixtureCountries)-1], "\n")+1)
	// The fixture's rows are 13 ranges, and its gap a 14th.
	for name, tc := range map[string]struct {
		bytes  int64
		ranges int
		loads  bool
	}{
		"at both bounds":           {whole, 14, true},
		"one range past its bound": {whole, 13, false},
		"one byte past its bound":  {whole - 1, 14, false},
		"cut after a line":         {lastLine, 14, false},
	} {
		loaded := &countryTable{month: "2026-10"}
		setCountries(loaded)
		maxCountryTable, maxCountryRanges = tc.bytes, tc.ranges
		err := refreshCountriesOnce(time.Date(2026, time.November, 2, 0, 0, 0, 0, time.UTC))
		if tc.loads != (err == nil && currentCountries().month == "2026-11") {
			t.Errorf("%s: err %v, table %s, want loaded %v", name, err, currentCountries().month, tc.loads)
		}
		if !tc.loads && currentCountries() != loaded {
			t.Errorf("%s: the loaded table was replaced", name)
		}
	}
}

// countryServer serves fixtureCountries gzipped for the given months and 404
// for any other, counting requests.
type countryServer struct {
	mu       sync.Mutex
	months   map[string]bool
	requests []string
}

func (s *countryServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	month := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/dbip-country-lite-"), ".csv.gz")
	s.requests = append(s.requests, month)
	if !s.months[month] {
		http.NotFound(w, r)
		return
	}
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = z.Write([]byte(fixtureCountries))
	_ = z.Close()
	_, _ = w.Write(b.Bytes())
}

func (s *countryServer) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.requests
	s.requests = nil
	return r
}

// The loader takes the month's table, the previous month's while DB-IP has
// not published the new one, and keeps what it has when a download fails.
func TestCountryTableRefresh(t *testing.T) {
	srv := &countryServer{months: map[string]bool{"2026-10": true}}
	server := httptest.NewServer(srv)
	t.Cleanup(server.Close)
	saved := countryTableURL
	countryTableURL = server.URL + "/dbip-country-lite-%s.csv.gz"
	t.Cleanup(func() { countryTableURL = saved; setCountries(nil) })
	setCountries(nil)

	nov := time.Date(2026, time.November, 1, 0, 30, 0, 0, time.UTC)
	if err := refreshCountriesOnce(nov); err != nil {
		t.Fatal(err)
	}
	if got := srv.take(); strings.Join(got, ",") != "2026-11,2026-10" {
		t.Errorf("requests %q, want November then October", got)
	}
	if tab := currentCountries(); tab == nil || tab.month != "2026-10" || country(net.ParseIP("46.4.0.1")) != "DE" {
		t.Fatalf("table %+v, want October's loaded", tab)
	}
	// October's is loaded and November's is still missing: one request.
	if err := refreshCountriesOnce(nov.Add(24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := srv.take(); strings.Join(got, ",") != "2026-11" {
		t.Errorf("requests %q, want November alone", got)
	}
	srv.mu.Lock()
	srv.months["2026-11"] = true
	srv.mu.Unlock()
	if err := refreshCountriesOnce(nov.Add(48 * time.Hour)); err != nil || currentCountries().month != "2026-11" {
		t.Fatalf("err %v, table %s, want November's", err, currentCountries().month)
	}
	_ = srv.take()
	// November's is current: no request at all.
	if err := refreshCountriesOnce(nov.Add(72 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := srv.take(); len(got) != 0 {
		t.Errorf("requests %q, want none", got)
	}
	// January finds neither its own month nor December's: it fails and keeps
	// November's.
	if err := refreshCountriesOnce(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("no table for January or December, want an error")
	}
	if got := srv.take(); strings.Join(got, ",") != "2027-01,2026-12" || currentCountries().month != "2026-11" {
		t.Errorf("requests %q table %s, want both months tried and November's kept", got, currentCountries().month)
	}
	// The previous month of March 31 is February.
	_ = refreshCountriesOnce(time.Date(2027, time.March, 31, 23, 0, 0, 0, time.UTC))
	if got := srv.take(); strings.Join(got, ",") != "2027-03,2027-02" {
		t.Errorf("requests %q, want March then February", got)
	}
}

// torListServer answers the exit list's path with the handler under test.
func torListServer(t *testing.T, serve http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(serve)
	saved := torExitsURL
	torExitsURL = server.URL + "/torbulkexitlist"
	t.Cleanup(func() {
		server.Close()
		torExitsURL = saved
		setTorExits(nil)
		setCountries(nil)
	})
}

// w4/885: a client on the Tor Project's list of exits reads Cloudflare's T1,
// and any other its country. A refresh takes the new list whole, so an exit
// that has left it reads its country again.
func TestTorExitReadsT1(t *testing.T) {
	list := "46.4.0.1\n198.51.100.20\n2001:200::1\n"
	torListServer(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(list)) })
	table, err := parseCountries(strings.NewReader(fixtureCountries))
	if err != nil {
		t.Fatal(err)
	}
	setCountries(table)
	reads := func(when string, want map[string]string) {
		t.Helper()
		for ip, code := range want {
			if got := country(net.ParseIP(ip)); got != code {
				t.Errorf("%s: %s = %s, want %s", when, ip, got, code)
			}
		}
	}
	reads("before a list loads", map[string]string{"46.4.0.1": "DE", "198.51.100.20": "XX"})
	if err := refreshTorExitsOnce(); err != nil {
		t.Fatal(err)
	}
	reads("with the list", map[string]string{
		"46.4.0.1":           "T1",
		"::ffff:46.4.0.1":    "T1", // v4-mapped reads as IPv4
		"198.51.100.20":      "T1", // no country needed
		"2001:200:0:0::0:1":  "T1",
		"46.4.0.2":           "DE",
		"8.8.8.8":            "US",
		"2001:200::2":        "JP",
		"255.255.255.255":    "XX",
		"2a01:4f8:fff2:7::1": "XX",
	})
	list = "8.8.8.8"
	if err := refreshTorExitsOnce(); err != nil {
		t.Fatal(err)
	}
	reads("with the next list", map[string]string{"46.4.0.1": "DE", "8.8.8.8": "T1"})
	setCountries(nil)
	reads("with no country table", map[string]string{"46.4.0.1": "XX", "8.8.8.8": "T1"})
}

// A download that fails, or brings anything but a whole list, keeps the list
// already loaded.
func TestTorExitsKeepTheLastListWhenARefreshFails(t *testing.T) {
	answer := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}
	var serve http.HandlerFunc
	torListServer(t, func(w http.ResponseWriter, r *http.Request) { serve(w, r) })
	serve = answer(http.StatusOK, "46.4.0.1\n")
	if err := refreshTorExitsOnce(); err != nil {
		t.Fatal(err)
	}
	line := "192.0.2.1\n"
	for name, refused := range map[string]http.HandlerFunc{
		"an error":              answer(http.StatusServiceUnavailable, "8.8.8.8\n"),
		"an empty file":         answer(http.StatusOK, ""),
		"a page":                answer(http.StatusOK, "<html>moved</html>\n"),
		"a broken line":         answer(http.StatusOK, "8.8.8.8\n8.8.8\n"),
		"more than it may hold": answer(http.StatusOK, strings.Repeat(line, maxTorExits/len(line)+1)),
		"a connection cut after a line": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			_, _ = w.Write([]byte("8.8.8.8\n"))
		},
	} {
		serve = refused
		if err := refreshTorExitsOnce(); err == nil {
			t.Errorf("%s: loaded, want an error", name)
		}
		if got := country(net.ParseIP("46.4.0.1")); got != "T1" {
			t.Errorf("%s: 46.4.0.1 = %s, want the last list's T1", name, got)
		}
		if got := country(net.ParseIP("8.8.8.8")); got != "XX" {
			t.Errorf("%s: 8.8.8.8 = %s, want it left out", name, got)
		}
	}
}

// A download that hangs holds no request up: the country is the one sent
// before it began.
func TestTorExitsDownloadHoldsNoRequestUp(t *testing.T) {
	asked, release := make(chan bool), make(chan bool)
	torListServer(t, func(w http.ResponseWriter, r *http.Request) {
		asked <- true
		<-release
		_, _ = w.Write([]byte("46.4.0.1\n"))
	})
	table, err := parseCountries(strings.NewReader(fixtureCountries))
	if err != nil {
		t.Fatal(err)
	}
	setCountries(table)
	done := make(chan error)
	go func() { done <- refreshTorExitsOnce() }()
	<-asked
	answered := make(chan string)
	go func() { answered <- country(net.ParseIP("46.4.0.1")) }()
	select {
	case got := <-answered:
		if got != "DE" {
			t.Errorf("during the download 46.4.0.1 = %s, want DE", got)
		}
	case <-time.After(10 * time.Second):
		t.Error("the country waited for the download")
	}
	release <- true
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := country(net.ParseIP("46.4.0.1")); got != "T1" {
		t.Errorf("after it 46.4.0.1 = %s, want T1", got)
	}
}

// A refresh that panics is a failed one: under Traefik it would otherwise end
// the edge.
func TestARefreshThatPanicsIsAnError(t *testing.T) {
	if err := withoutPanic(func() error { panic("broken") }); err == nil || err.Error() != "panic: broken" {
		t.Errorf("err %v, want the panic's", err)
	}
	if err := withoutPanic(func() error { return nil }); err != nil {
		t.Errorf("err %v, want none", err)
	}
}
