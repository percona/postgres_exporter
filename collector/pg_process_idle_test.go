// Copyright 2026 Percona LLC
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package collector

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

func TestPGProcessIdleCollectorNoIdleSessions(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Error opening a stub db connection: %s", err)
	}
	defer db.Close()

	inst := &instance{db: db}

	columns := []string{"state", "application_name", "seconds_sum", "seconds_count", "seconds", "seconds_bucket"}
	mock.ExpectQuery("WITH").WillReturnRows(sqlmock.NewRows(columns))

	ch := make(chan prometheus.Metric, 1)
	c := PGProcessIdleCollector{}
	if err := c.Update(context.Background(), inst, ch); err != nil {
		t.Errorf("Error calling PGProcessIdleCollector.Update: %s", err)
	}
	close(ch)

	if m, ok := <-ch; ok {
		t.Errorf("unexpected metric: %s", m.Desc())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled exceptions: %s", err)
	}
}

func TestPGProcessIdleCollectorGroups(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Error opening a stub db connection: %s", err)
	}
	defer db.Close()

	inst := &instance{db: db}

	columns := []string{"state", "application_name", "seconds_sum", "seconds_count", "seconds", "seconds_bucket"}
	rows := sqlmock.NewRows(columns).
		AddRow("idle", "psql", 12.0, 2, "{1,2,5}", "{0,1,2}").
		AddRow("idle in transaction", "app", 3.0, 1, "{1,2,5}", "{0,0,1}")
	mock.ExpectQuery("WITH").WillReturnRows(rows)

	ch := make(chan prometheus.Metric, 2)
	c := PGProcessIdleCollector{}
	if err := c.Update(context.Background(), inst, ch); err != nil {
		t.Errorf("Error calling PGProcessIdleCollector.Update: %s", err)
	}
	close(ch)

	type histogram struct {
		state, applicationName string
		count                  uint64
		sum                    float64
		buckets                string
	}
	var got []histogram
	for m := range ch {
		pb := &dto.Metric{}
		if err := m.Write(pb); err != nil {
			t.Fatalf("Error writing metric: %s", err)
		}
		labels := make(labelMap, len(pb.Label))
		for _, l := range pb.Label {
			labels[l.GetName()] = l.GetValue()
		}
		var buckets []string
		for _, b := range pb.GetHistogram().GetBucket() {
			buckets = append(buckets, fmt.Sprintf("%g:%d", b.GetUpperBound(), b.GetCumulativeCount()))
		}
		got = append(got, histogram{
			state:           labels["state"],
			applicationName: labels["application_name"],
			count:           pb.GetHistogram().GetSampleCount(),
			sum:             pb.GetHistogram().GetSampleSum(),
			buckets:         strings.Join(buckets, " "),
		})
	}

	want := []histogram{
		{state: "idle", applicationName: "psql", count: 2, sum: 12, buckets: "1:0 2:1 5:2"},
		{state: "idle in transaction", applicationName: "app", count: 1, sum: 3, buckets: "1:0 2:0 5:1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled exceptions: %s", err)
	}
}
