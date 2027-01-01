package model

import (
	"testing"
	"time"
)

func TestUTCTimeScanValue(t *testing.T) {
	want := time.Date(2027, 1, 2, 4, 5, 6, 123000000, time.UTC)
	u := NewUTCTime(want.In(time.FixedZone("CST", 8*3600)))
	v, err := u.Value()
	if err != nil || v != "2027-01-02 04:05:06.123" {
		t.Fatalf("value=%v err=%v", v, err)
	}
	for _, input := range []any{
		"2027-01-02 04:05:06.123",
		[]byte("2027-01-02 04:05:06.123"),
		time.Date(2027, 1, 2, 4, 5, 6, 123000000, time.FixedZone("CST", 8*3600)),
	} {
		var got UTCTime
		if err := got.Scan(input); err != nil || !got.UTC().Equal(want) {
			t.Fatalf("scan %T got=%v err=%v", input, got.UTC(), err)
		}
	}
	var null NullUTCTime
	if err := null.Scan(nil); err != nil || null.Valid {
		t.Fatalf("null scan valid=%v err=%v", null.Valid, err)
	}
	if v, _ := null.Value(); v != nil {
		t.Fatalf("null value=%v", v)
	}
	var bad UTCTime
	if err := bad.Scan(nil); err == nil {
		t.Fatal("NULL into UTCTime accepted")
	}
	if err := bad.Scan("not-a-time"); err == nil {
		t.Fatal("invalid string accepted")
	}
	if (UTCTime{}).GormDataType() != "datetime(3)" || (NullUTCTime{}).GormDataType() != "datetime(3)" {
		t.Fatal("GormDataType must be datetime(3)")
	}
}
