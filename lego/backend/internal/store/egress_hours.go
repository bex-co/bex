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

package store

import (
	"context"
	"crypto/sha256"
	"log"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// egress_hours.go is the egress reads' memory of ended hours (w27/008),
// egressquery.HourStore: a cache of Prometheus's answers that outlives a
// process, keyed by the query's digest.

// egressHoursMaxBytes bounds the table and its indexes. What a read stores is
// the caller's choice (a chart's step, a service's hosts), and a full volume
// would stop the control plane.
const egressHoursMaxBytes = 512 << 20

// EgressHours returns the answers stored for query in the hours that end from
// first through last, keyed by the hour's end.
func (s *PGStore) EgressHours(ctx context.Context, query string, first, last time.Time) (map[time.Time]string, error) {
	digest := sha256.Sum256([]byte(query))
	rows, err := s.Pool.Query(ctx, `
		SELECT hour_end, answer FROM egress_hours
		 WHERE query = $1 AND hour_end BETWEEN $2 AND $3`, digest[:], first.UTC(), last.UTC())
	if err != nil {
		return nil, classify("egress_hour", err)
	}
	answers := map[time.Time]string{}
	var end time.Time
	var answer string
	if _, err := pgx.ForEachRow(rows, []any{&end, &answer}, func() error {
		answers[end.UTC()] = answer
		return nil
	}); err != nil {
		return nil, classify("egress_hour", err)
	}
	return answers, nil
}

// SaveEgressHours stores query's answers by the end of their hour, over any it
// holds for those hours.
func (s *PGStore) SaveEgressHours(ctx context.Context, query string, answers map[time.Time]string) error {
	digest := sha256.Sum256([]byte(query))
	// In one order, so two replicas saving the same hours never deadlock.
	ends := slices.SortedFunc(maps.Keys(answers), time.Time.Compare)
	values := make([]string, len(ends))
	for i, end := range ends {
		values[i] = answers[end]
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO egress_hours (query, hour_end, answer)
		SELECT $1::bytea, hour_end, answer FROM unnest($2::timestamptz[], $3::text[]) AS hours(hour_end, answer)
		ON CONFLICT (query, hour_end) DO UPDATE SET answer = EXCLUDED.answer`, digest[:], ends, values)
	return classify("egress_hour", err)
}

// PruneEgressHours deletes the hours that ended before before, and all of them
// when the table has outgrown its bound: a read then asks Prometheus again.
func (s *PGStore) PruneEgressHours(ctx context.Context, before time.Time) error {
	return s.pruneEgressHours(ctx, before, egressHoursMaxBytes)
}

func (s *PGStore) pruneEgressHours(ctx context.Context, before time.Time, maxBytes int64) error {
	if _, err := s.Pool.Exec(ctx, `DELETE FROM egress_hours WHERE hour_end < $1`, before.UTC()); err != nil {
		return classify("egress_hour", err)
	}
	var size int64
	if err := s.Pool.QueryRow(ctx, `SELECT pg_total_relation_size('egress_hours')`).Scan(&size); err != nil {
		return classify("egress_hour", err)
	}
	if size <= maxBytes {
		return nil
	}
	log.Printf("store: egress_hours holds %d bytes, past its bound of %d: emptying it", size, maxBytes)
	_, err := s.Pool.Exec(ctx, `TRUNCATE egress_hours`)
	return classify("egress_hour", err)
}
