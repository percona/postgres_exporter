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
	"database/sql/driver"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/blang/semver/v4"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var statStatementsColumns = []string{
	"user", "datname", "queryid", "calls_total", "seconds_total", "rows_total", "block_read_seconds_total", "block_write_seconds_total",
}

// statStatementsMetrics runs the collector against a server of version with one row of values and returns its metrics.
func statStatementsMetrics(t *testing.T, version, query string, row ...driver.Value) map[string][]MetricResult {
	t.Helper()

	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectQuery(sanitizeQuery(query)).WillReturnRows(sqlmock.NewRows(statStatementsColumns).AddRow(row...))

	metrics := collected(t, func(ch chan<- prometheus.Metric) error {
		return PerconaPGStatStatementsCollector{}.Update(context.Background(), &instance{db: db, version: semver.MustParse(version)}, ch)
	})
	assert.NoError(t, mock.ExpectationsWereMet())
	return metrics
}

func TestPerconaPGStatStatementsCollectorQueryOfTheVersion(t *testing.T) {
	for version, query := range map[string]string{
		"12.0.0": perconaPGStatStatementsQuery,
		"13.0.0": perconaPGStatStatementsQueryPG13,
		"17.0.0": perconaPGStatStatementsQueryPG13,
		"18.0.0": perconaPGStatStatementsQueryPG13,
	} {
		metrics := statStatementsMetrics(t, version, query, "postgres", "postgres", "1500", 5, 0.4, 23, 0.1, 0.2)

		labels := labelMap{"user": "postgres", "datname": "postgres", "queryid": "1500"}
		assert.Equal(t, map[string][]MetricResult{
			"pg_stat_statements_calls_total":               {{labels: labels, value: 5, metricType: dto.MetricType_COUNTER}},
			"pg_stat_statements_seconds_total":             {{labels: labels, value: 0.4, metricType: dto.MetricType_COUNTER}},
			"pg_stat_statements_rows_total":                {{labels: labels, value: 23, metricType: dto.MetricType_COUNTER}},
			"pg_stat_statements_block_read_seconds_total":  {{labels: labels, value: 0.1, metricType: dto.MetricType_COUNTER}},
			"pg_stat_statements_block_write_seconds_total": {{labels: labels, value: 0.2, metricType: dto.MetricType_COUNTER}},
		}, metrics, version)
	}
}

func TestPerconaPGStatStatementsCollectorNullValues(t *testing.T) {
	metrics := statStatementsMetrics(t, "13.0.0", perconaPGStatStatementsQueryPG13, nil, nil, nil, nil, nil, nil, nil, nil)

	labels := labelMap{"user": "unknown", "datname": "unknown", "queryid": "unknown"}
	for _, name := range []string{
		"pg_stat_statements_calls_total", "pg_stat_statements_seconds_total", "pg_stat_statements_rows_total",
		"pg_stat_statements_block_read_seconds_total", "pg_stat_statements_block_write_seconds_total",
	} {
		assert.Equal(t, []MetricResult{{labels: labels, value: 0, metricType: dto.MetricType_COUNTER}}, metrics[name], name)
	}
}

func TestPerconaPGStatStatementsQueriesOfPMM(t *testing.T) {
	// PostgreSQL 17 renamed blk_read_time and blk_write_time, so the query fails there.
	assert.Contains(t, perconaPGStatStatementsQueryPG13, "pg_stat_statements.blk_read_time / 1000.0 as block_read_seconds_total")
	for _, query := range []string{perconaPGStatStatementsQuery, perconaPGStatStatementsQueryPG13} {
		assert.Contains(t, query, "FROM pg_stat_statements\n")
		assert.Contains(t, query, "LIMIT 100;")
		assert.NotContains(t, query, "query,")
	}
}
