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
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/prometheus/client_golang/prometheus"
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
