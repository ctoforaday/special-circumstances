package recordsql

import (
	"database/sql"
	"fmt"
)

// DeliveryRow is one row of the report_delivery view: a completed delivery of report text to a seat.
type DeliveryRow struct {
	EventID    int64
	SeatID     string
	SittingID  int64 // 0 for a row in no sitting
	Head       int64
	SatThrough bool
	// Whole is a lens's delivery being the whole report; false for a seat that is no lens.
	Whole bool
}

const reportDeliveriesSQL = `SELECT "event_id", "seat_id", COALESCE("sitting_id", 0), "head", "sat_through", "whole"
  FROM "report_delivery" ORDER BY "event_id"`

// ReportDeliveries is the report_delivery view, in record order.
func ReportDeliveries(q Querier) ([]DeliveryRow, error) {
	rows, err := q.Query(reportDeliveriesSQL)
	if err != nil {
		return nil, fmt.Errorf("reading report_delivery: %w", err)
	}
	defer rows.Close()
	var out []DeliveryRow
	for rows.Next() {
		var r DeliveryRow
		var whole sql.NullBool
		if err := rows.Scan(&r.EventID, &r.SeatID, &r.SittingID, &r.Head, &r.SatThrough, &whole); err != nil {
			return nil, fmt.Errorf("reading report_delivery: %w", err)
		}
		r.Whole = whole.Bool
		out = append(out, r)
	}
	return out, rows.Err()
}
