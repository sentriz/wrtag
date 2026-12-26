// Package partialdate provides dates that may only give the year or month.
package partialdate

import (
	"time"
)

type Date struct {
	time.Time
	Precision Precision
}

type Precision uint8

const (
	Day Precision = iota
	Month
	Year
)

// Parse is like [time.Parse], but drops the time of day and keeps whether the layout gave a day or month.
func Parse(layout, value string) (Date, error) {
	t, err := time.Parse(layout, value)
	if err != nil {
		return Date{}, err
	}
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)

	// dates a day or month apart only format differently if the layout has a day or month
	jan1 := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)
	d := Date{Time: t}
	switch {
	case jan1.Format(layout) != jan1.AddDate(0, 0, 1).Format(layout):
		d.Precision = Day
	case jan1.Format(layout) != jan1.AddDate(0, 1, 0).Format(layout):
		d.Precision = Month
	default:
		d.Precision = Year
	}
	return d, nil
}

func (d Date) String() string {
	switch {
	case d.IsZero():
		return ""
	case d.Precision == Year:
		return d.Format("2006")
	case d.Precision == Month:
		return d.Format("2006-01")
	default:
		return d.Format(time.DateOnly)
	}
}
