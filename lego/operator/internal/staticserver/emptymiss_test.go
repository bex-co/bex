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

package staticserver

import (
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

// w8-routine/596: Render's CDN stores the empty 200 of a path no key can name
// under the host and path it was asked for, as it stores a file. Rows as
// captured 2026-12-31 on wc3v, create-react-app and sveltekit-static
// .onrender.com.
func TestTheEmpty200IsStoredPerHostAndPath(t *testing.T) {
	_, origin, ask := newAnyHostHandler(&Site{Routes: []StaticRoute{
		{Type: "rewrite", Source: "/*", Destination: "/index.html"},
	}}, unnameableSiteObjs())
	upgrade := http.Header{"Upgrade": {"foo"}}
	for i, tc := range []struct {
		host, method, path string
		header             http.Header
		status             string
	}{
		{testHost, "GET", "/zz%E9/b", nil, "MISS"},
		{testHost, "GET", "/zz%E9/b", nil, "HIT"},
		{testHost, "HEAD", "/zz%E9/b", nil, "HIT"},
		{testHost, "GET", "/zz%E9/b?q=1", nil, "HIT"},
		{testHost, "GET", "/zz%e9/b", nil, "HIT"},
		{testHost, "GET", "//zz%E9/b", nil, "HIT"},
		{testHost, "GET", "/./zz%E9/b", nil, "HIT"},
		{testHost, "GET", "/x/../zz%E9/b", nil, "HIT"},
		{testHost, "GET", "/%7a%7A%E9/%62", nil, "HIT"},
		{testHost, "GET", "/zz%E9%2Fb", nil, "MISS"},
		{testHost, "GET", "/zz%E9%2fb", nil, "HIT"},
		{testHost, "GET", "/zz%E9/b/", nil, "MISS"},
		{testHost, "GET", "/zz%E9/b%20", nil, "MISS"},
		{testHost, "GET", "/ZZ%E9/b", nil, "MISS"},
		{testHost + ":8081", "GET", "/zz%E9/b", nil, "MISS"},
		{testHost + ":8081", "GET", "/zz%E9/b", nil, "HIT"},
		{"www.example.com", "GET", "/zz%E9/b", nil, "MISS"},

		// Any first request but another method's and an Upgrade stores it.
		{testHost, "HEAD", "/%ff", nil, "MISS"},
		{testHost, "GET", "/%ff", nil, "HIT"},
		{testHost, "GET", "/%fe?q=1", nil, "MISS"},
		{testHost, "GET", "/%fe", nil, "HIT"},
		{testHost, "GET", "/%fd", http.Header{"Range": {"bytes=0-1"}}, "MISS"},
		{testHost, "GET", "/%fd", nil, "HIT"},
		{testHost, "POST", "/%fc", nil, "DYNAMIC"},
		{testHost, "GET", "/%fc", upgrade, "MISS"},
		{testHost, "GET", "/%fc", nil, "MISS"},
		{testHost, "GET", "/%fc", upgrade, "MISS"},
		{testHost, "HEAD", "/%fc", upgrade, "MISS"},
		{testHost, "GET", "/%fc", nil, "HIT"},

		{testHost, "GET", "/" + repeatX(950), nil, "MISS"},
		{testHost, "GET", "/" + repeatX(950), nil, "HIT"},
		{testHost, "GET", "/" + repeatX(951), nil, "MISS"},
	} {
		hdr := ask(tc.host, tc.method, tc.path, tc.header).Header()
		if got := hdr.Get("Cf-Cache-Status"); got != tc.status {
			t.Errorf("#%d %s %s%.24s %v: %s, want %s", i, tc.method, tc.host, tc.path, tc.header, got, tc.status)
		}
		vary := "accept-encoding"
		if tc.header.Get("Upgrade") != "" || tc.method == "POST" {
			vary = ""
		}
		if got := hdr.Get("Vary"); got != vary {
			t.Errorf("#%d %s %s%.24s %v: Vary = %q, want %q", i, tc.method, tc.host, tc.path, tc.header, got, vary)
		}
	}
	assertStoreGets(t, origin, map[string]int{})
}

// w8-routine/596: Render's CDN keeps its copy of the empty 200 for 300 seconds,
// with the Last-Modified it was made with, and then has a new one made
// (captured 2026-12-31 on wc3v, create-react-app and vue .onrender.com, 18
// paths). A deploy leaves none.
func TestTheEmpty200sCopyLasts300Seconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		site := &Site{}
		_, _, ask := newAnyHostHandler(site, nil)
		start := time.Now()
		read := func() string {
			hdr := ask(testHost, http.MethodGet, "/%ff", nil).Header()
			made, err := http.ParseTime(hdr.Get("Last-Modified"))
			if err != nil {
				t.Fatal(err)
			}
			return fmt.Sprintf("%s made %v Age %s", hdr.Get("Cf-Cache-Status"), made.Sub(start), hdr.Get("Age"))
		}
		for _, tc := range []struct {
			at   time.Duration
			want string
		}{
			{0, "MISS made 0s Age "},
			{0, "HIT made 0s Age 0"},
			{99900 * time.Millisecond, "HIT made 0s Age 99"},
			{299 * time.Second, "HIT made 0s Age 299"},
			{300 * time.Second, "EXPIRED made 5m0s Age "},
			{302 * time.Second, "HIT made 5m0s Age 2"},
			{599 * time.Second, "HIT made 5m0s Age 299"},
			{1000 * time.Second, "EXPIRED made 16m40s Age "},
		} {
			time.Sleep(time.Until(start.Add(tc.at)))
			if got := read(); got != tc.want {
				t.Errorf("after %v: %s, want %s", tc.at, got, tc.want)
			}
		}
		site.Revision = "rev-4"
		if got, want := read(), "MISS made 16m40s Age "; got != want {
			t.Errorf("the next revision: %s, want %s", got, want)
		}
	})
}

// w8-routine/596: what the empty 200 answers to a condition or a Range, made
// for the request and then stored, to a GET and to a HEAD (captured 2026-12-31
// on wc3v, create-react-app and vue .onrender.com).
func TestTheEmpty200AnswersConditionsAndRanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(500 * time.Millisecond) // the copy is made within a second
		date := func(d time.Duration) string { return time.Now().UTC().Add(d).Format(http.TimeFormat) }
		later := date(24 * time.Hour)
		for i, tc := range []struct {
			header        http.Header
			first, stored int
		}{
			{http.Header{"If-Modified-Since": {date(0)}}, 200, 304},
			{http.Header{"If-Modified-Since": {date(-time.Second)}}, 200, 200},
			{http.Header{"If-Modified-Since": {later}}, 200, 304},
			{http.Header{"If-Modified-Since": {"Friday, 01-Jan-27 23:00:00 GMT"}}, 200, 304},
			{http.Header{"If-Modified-Since": {"Fri Jan  1 23:00:00 2027"}}, 200, 304},
			{http.Header{"If-Modified-Since": {"yesterday"}}, 200, 200},
			{http.Header{"If-Modified-Since": {later}, "If-None-Match": {`"x"`}}, 200, 200},
			{http.Header{"If-Modified-Since": {later}, "If-None-Match": {"*"}}, 200, 200},
			{http.Header{"If-Modified-Since": {later}, "If-None-Match": {""}}, 200, 200},
			{http.Header{"If-Modified-Since": {later}, "Range": {"bytes=0-1"}}, 416, 304},
			{http.Header{"If-Modified-Since": {later}, "Upgrade": {"foo"}}, 200, 200},
			{http.Header{"If-None-Match": {"*"}}, 200, 200},
			{http.Header{"If-Match": {`"x"`}}, 200, 200},
			{http.Header{"If-Unmodified-Since": {date(-time.Hour)}}, 200, 200},
			{http.Header{"Range": {"bytes=0-"}}, 416, 416},
			{http.Header{"Range": {"bytes=5-9"}}, 416, 416},
			{http.Header{"Range": {"bytes=0-1,1-4"}}, 416, 416},
			{http.Header{"Range": {"bytes="}}, 416, 416},
			{http.Header{"Range": {"bytes=-0"}}, 416, 416},
			{http.Header{"Range": {"bytes=-5"}}, 200, 200},
			{http.Header{"Range": {"bytes=0-1,-1"}}, 200, 200},
			{http.Header{"Range": {"items=0-1"}}, 200, 200},
			{http.Header{"Range": {"bytes=0-1"}, "Upgrade": {"foo"}}, 416, 416},
			{http.Header{"Range": {"bytes=0-1"}, "If-Range": {date(0)}}, 200, 200},
			{http.Header{"Range": {"bytes=0-1"}, "If-Range": {`"x"`}}, 200, 200},
		} {
			h, _ := newTestHandler(t, Site{}, nil)
			for n, method := range []string{http.MethodGet, http.MethodGet, http.MethodHead} {
				want := tc.stored
				if n == 0 {
					want = tc.first
				}
				rec := doWith(h, method, "/%ff", tc.header)
				if rec.Code != want || rec.Body.Len() != 0 {
					t.Errorf("#%d %s %v, request %d: %d %q, want an empty %d", i, method, tc.header, n+1, rec.Code, rec.Body, want)
				}
				fields := map[string]string{"Content-Length": "0", "Accept-Ranges": "bytes", "Last-Modified": date(0), "Content-Range": ""}
				switch want {
				case http.StatusNotModified:
					fields["Content-Length"], fields["Accept-Ranges"] = "", ""
				case http.StatusRequestedRangeNotSatisfiable:
					fields["Content-Range"], fields["Accept-Ranges"], fields["Last-Modified"] = "bytes */0", "", ""
				}
				for name, want := range fields {
					if got := rec.Header().Get(name); got != want {
						t.Errorf("#%d %s %v, request %d: %s = %q, want %q", i, method, tc.header, n+1, name, got, want)
					}
				}
			}
		}
	})
}

// w8-routine/596: the replica that owns the path answers it, so the pool reads
// MISS once, whichever replica each request reaches.
func TestThePoolStoresTheEmpty200Once(t *testing.T) {
	pool := newPool(t, peerSite, newFakeOrigin(nil), nil)
	for n := range 16 {
		p := fmt.Sprintf("/%%ff%d", n)
		if n%2 == 0 {
			p = "/" + repeatX(renderEmptyMissKeyBytes+n)
		}
		for i, want := range []string{"MISS", "HIT", "HIT"} {
			res, body := getVia(t, pool[(n/2+i)%2], p, nil)
			assertRendersEmpty200(t, fmt.Sprintf("GET %.24s (%d)", p, len(p)), res.StatusCode, res.Header, string(body))
			if got := res.Header.Get("Cf-Cache-Status"); got != want {
				t.Errorf("GET %.24s (%d), request %d: %s, want %s", p, len(p), i+1, got, want)
			}
		}
	}
}
