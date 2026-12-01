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
	"database/sql"
	"log/slog"

	"github.com/blang/semver/v4"
	"github.com/prometheus/client_golang/prometheus"
)

// PerconaPGStatStatementsCollector is the stat_statements collector of PMM: the 100 slowest
// statements, without their text. Its query reads columns PostgreSQL 17 renamed, so it fails there.
type PerconaPGStatStatementsCollector struct {
	log *slog.Logger
}

func NewPerconaPGStatStatementsCollector(config collectorConfig) (Collector, error) {
	return &PerconaPGStatStatementsCollector{log: config.logger}, nil
}

const (
	perconaPGStatStatementsQuery = `SELECT
		pg_get_userbyid(userid) as user,
		pg_database.datname,
		pg_stat_statements.queryid,
		pg_stat_statements.calls as calls_total,
		pg_stat_statements.total_time / 1000.0 as seconds_total,
		pg_stat_statements.rows as rows_total,
		pg_stat_statements.blk_read_time / 1000.0 as block_read_seconds_total,
		pg_stat_statements.blk_write_time / 1000.0 as block_write_seconds_total
		FROM pg_stat_statements
	JOIN pg_database
		ON pg_database.oid = pg_stat_statements.dbid
	WHERE
		total_time > (
		SELECT percentile_cont(0.1)
			WITHIN GROUP (ORDER BY total_time)
			FROM pg_stat_statements
		)
	ORDER BY seconds_total DESC
	LIMIT 100;`

	perconaPGStatStatementsQueryPG13 = `SELECT
		pg_get_userbyid(userid) as user,
		pg_database.datname,
		pg_stat_statements.queryid,
		pg_stat_statements.calls as calls_total,
		pg_stat_statements.total_exec_time / 1000.0 as seconds_total,
		pg_stat_statements.rows as rows_total,
		pg_stat_statements.blk_read_time / 1000.0 as block_read_seconds_total,
		pg_stat_statements.blk_write_time / 1000.0 as block_write_seconds_total
		FROM pg_stat_statements
	JOIN pg_database
		ON pg_database.oid = pg_stat_statements.dbid
	WHERE
		total_exec_time > (
		SELECT percentile_cont(0.1)
			WITHIN GROUP (ORDER BY total_exec_time)
			FROM pg_stat_statements
		)
	ORDER BY seconds_total DESC
	LIMIT 100;`
)

func (PerconaPGStatStatementsCollector) Update(ctx context.Context, instance *instance, ch chan<- prometheus.Metric) error {
	query := perconaPGStatStatementsQuery
	if instance.version.GE(semver.MustParse("13.0.0")) {
		query = perconaPGStatStatementsQueryPG13
	}

	db := instance.getDB()
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var user, datname, queryid sql.NullString
		var callsTotal, rowsTotal sql.NullInt64
		var secondsTotal, blockReadSecondsTotal, blockWriteSecondsTotal sql.NullFloat64

		err := rows.Scan(&user, &datname, &queryid, &callsTotal, &secondsTotal, &rowsTotal, &blockReadSecondsTotal, &blockWriteSecondsTotal)
		if err != nil {
			return err
		}

		labels := []string{"unknown", "unknown", "unknown"}
		if user.Valid {
			labels[0] = user.String
		}
		if datname.Valid {
			labels[1] = datname.String
		}
		if queryid.Valid {
			labels[2] = queryid.String
		}

		ch <- prometheus.MustNewConstMetric(statStatementsCallsTotal, prometheus.CounterValue, float64(callsTotal.Int64), labels...)
		ch <- prometheus.MustNewConstMetric(statStatementsSecondsTotal, prometheus.CounterValue, secondsTotal.Float64, labels...)
		ch <- prometheus.MustNewConstMetric(statStatementsRowsTotal, prometheus.CounterValue, float64(rowsTotal.Int64), labels...)
		ch <- prometheus.MustNewConstMetric(statStatementsBlockReadSecondsTotal, prometheus.CounterValue, blockReadSecondsTotal.Float64, labels...)
		ch <- prometheus.MustNewConstMetric(statStatementsBlockWriteSecondsTotal, prometheus.CounterValue, blockWriteSecondsTotal.Float64, labels...)
	}
	return rows.Err()
}
