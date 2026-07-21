package pgconv

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestDurationNullIsNil(t *testing.T) {
	if got := Duration(pgtype.Interval{}); got != nil {
		t.Errorf("Duration(invalid) = %v, want nil", got)
	}
	if got := Seconds(pgtype.Interval{}); got != nil {
		t.Errorf("Seconds(invalid) = %v, want nil", got)
	}
}

func TestDurationSumsAllComponents(t *testing.T) {
	iv := pgtype.Interval{Microseconds: 1_500_000, Days: 2, Months: 1, Valid: true}
	want := 1500*time.Millisecond + 2*24*time.Hour + daysPerMonth*24*time.Hour

	got := Duration(iv)
	if got == nil {
		t.Fatal("Duration(valid) = nil, want a value")
	}
	if *got != want {
		t.Errorf("Duration = %v, want %v", *got, want)
	}
}

func TestSecondsMatchesDuration(t *testing.T) {
	iv := pgtype.Interval{Microseconds: 2_250_000, Valid: true}

	got := Seconds(iv)
	if got == nil {
		t.Fatal("Seconds(valid) = nil, want a value")
	}
	if *got != 2.25 {
		t.Errorf("Seconds = %v, want 2.25", *got)
	}
}

func TestDurationZeroIntervalIsZero(t *testing.T) {
	got := Duration(pgtype.Interval{Valid: true})
	if got == nil {
		t.Fatal("Duration(zero) = nil, want a value")
	}
	if *got != 0 {
		t.Errorf("Duration = %v, want 0", *got)
	}
}
