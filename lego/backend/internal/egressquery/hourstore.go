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

package egressquery

import (
	"context"
	"encoding/json"
	"log"
	"time"
)

// HoursKept is how long an ended hour is kept, in a Reader and in its store:
// past the longest window a read covers.
const HoursKept = hoursKept * time.Hour

// hourStoreTimeout bounds one call to the store, so one that hangs delays a
// read and does not fail it.
const hourStoreTimeout = 5 * time.Second

// HourStore holds the answers of ended hours outside the process, so a Reader
// that starts empty, as every bex-api rollout's do, reads from Prometheus only
// the hours nobody has read (w27/008). It is a cache: an hour it lacks or fails
// to return is read from Prometheus, and emptying it loses nothing else.
type HourStore interface {
	// EgressHours returns the answers it holds for query in the hours that end
	// from first through last, keyed by the hour's end.
	EgressHours(ctx context.Context, query string, first, last time.Time) (map[time.Time]string, error)
	// SaveEgressHours stores query's answers, over any it holds for those hours.
	SaveEgressHours(ctx context.Context, query string, answers map[time.Time]string) error
}

// recall adds to kept the hours it lacks that the store holds, of those that
// end from first through last. An hour the store cannot give stays lacking.
func (r *Reader) recall(ctx context.Context, query string, kept *hourAnswers, first, last int64) {
	if r.Store == nil {
		return
	}
	held := func(end int64) bool {
		_, ok := kept.byEnd[end]
		return ok
	}
	for first <= last && held(first) {
		first += hourSeconds
	}
	for first <= last && held(last) {
		last -= hourSeconds
	}
	if first > last {
		return
	}
	storeCtx, cancel := context.WithTimeout(ctx, hourStoreTimeout)
	defer cancel()
	stored, err := r.Store.EgressHours(storeCtx, query, time.Unix(first, 0).UTC(), time.Unix(last, 0).UTC())
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("egressquery: read stored hours: %v", err)
		}
		return
	}
	series := map[termSeries]*termSeries{}
	for at, encoded := range stored {
		end := at.Unix()
		if held(end) {
			continue
		}
		answer, err := decodeHour(encoded, series)
		if err != nil {
			log.Printf("egressquery: stored hour ending %s: %v", at.UTC().Format(time.RFC3339), err)
			continue
		}
		kept.byEnd[end] = answer
	}
}

// share stores the ended hours a read got from Prometheus, also when the
// request it served has gone.
func (r *Reader) share(ctx context.Context, query string, ended map[int64][]termSample) {
	if r.Store == nil || len(ended) == 0 {
		return
	}
	answers := make(map[time.Time]string, len(ended))
	for end, answer := range ended {
		encoded, err := encodeHour(answer)
		if err != nil {
			log.Printf("egressquery: encode an hour: %v", err)
			return
		}
		answers[time.Unix(end, 0).UTC()] = encoded
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), hourStoreTimeout)
	defer cancel()
	if err := r.Store.SaveEgressHours(ctx, query, answers); err != nil {
		log.Printf("egressquery: store %d ended hours: %v", len(answers), err)
	}
}

// storedSeries is one series of a stored hour, its values oldest first.
type storedSeries struct {
	Term     string    `json:"t,omitempty"`
	Instance string    `json:"i,omitempty"`
	Labels   string    `json:"l,omitempty"`
	Values   []float64 `json:"v"`
}

// encodeHour writes an hour's answer for the store. Every float64 Prometheus
// answers is finite (parseSample), and JSON gives it back as it was.
func encodeHour(answer []termSample) (string, error) {
	stored := []storedSeries{}
	var last *termSeries
	for _, sample := range answer { // one series after another (byHour)
		if sample.series != last {
			last = sample.series
			stored = append(stored, storedSeries{Term: last.term, Instance: last.instance, Labels: last.labels})
		}
		of := &stored[len(stored)-1]
		of.Values = append(of.Values, sample.value)
	}
	encoded, err := json.Marshal(stored)
	return string(encoded), err
}

// decodeHour reads encodeHour's, sharing each series among the hours decoded
// with the same map.
func decodeHour(encoded string, series map[termSeries]*termSeries) ([]termSample, error) {
	var stored []storedSeries
	if err := json.Unmarshal([]byte(encoded), &stored); err != nil {
		return nil, err
	}
	var answer []termSample
	for _, s := range stored {
		key := termSeries{term: s.Term, instance: s.Instance, labels: s.Labels}
		shared := series[key]
		if shared == nil {
			shared = &key
			series[key] = shared
		}
		for _, value := range s.Values {
			answer = append(answer, termSample{shared, value})
		}
	}
	return answer, nil
}
