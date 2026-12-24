package candles

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const validRows = `1704067200000,42000,42300,41800,42100,0.125,true
1704081600000,42100,42550,42050,42400,0.0875,true
1704096000000,42400,42600,42200,42350,0.051,true
`

func TestReadWriteRoundTrip(t *testing.T) {
	fixturePath := filepath.Join("testdata", "synthetic_valid.csv")
	input, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := ReadCSV(bytes.NewReader(input), ReadOptions{})
	if err != nil {
		t.Fatalf("ReadCSV(fixture) error = %v", err)
	}

	var output bytes.Buffer
	if err := WriteCSV(&output, want); err != nil {
		t.Fatalf("WriteCSV() error = %v", err)
	}
	got, err := ReadCSV(&output, ReadOptions{})
	if err != nil {
		t.Fatalf("ReadCSV(round trip) error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip candles differ\n got: %#v\nwant: %#v", got, want)
	}
}

func TestReadCSVRejectsInvalidRows(t *testing.T) {
	tests := []struct {
		name string
		rows string
		want string
	}{
		{"malformed price", strings.Replace(validRows, "42000", "not-a-price", 1), "invalid open"},
		{"nonfinite price", strings.Replace(validRows, "42000", "NaN", 1), "nonpositive or nonfinite"},
		{"duplicate timestamp", strings.Replace(validRows, "1704081600000", "1704067200000", 1), "duplicate"},
		{"out of order", strings.Replace(validRows, "1704081600000", "1704052800000", 1), "strictly increasing"},
		{"nonaligned timestamp", strings.Replace(validRows, "1704081600000", "1704081600001", 1), "not aligned"},
		{"invalid high", strings.Replace(validRows, "42300", "41900", 1), "invalid OHLC bounds"},
		{"invalid low", strings.Replace(validRows, "41800", "42150", 1), "invalid OHLC bounds"},
		{"high below low", strings.Replace(validRows, "42300", "41700", 1), "invalid OHLC bounds"},
		{"negative volume", strings.Replace(validRows, "0.125", "-0.1", 1), "volume"},
		{"nonfinite volume", strings.Replace(validRows, "0.125", "Inf", 1), "volume"},
		{"unconfirmed candle", strings.Replace(validRows, "0.0875,true", "0.0875,false", 1), "unconfirmed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ReadCSV(strings.NewReader(csvWithRows(tt.rows)), ReadOptions{})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ReadCSV() error = %v, want text %q", err, tt.want)
			}
		})
	}
}

func TestReadCSVRejectsUnexpectedGap(t *testing.T) {
	rows := strings.Replace(validRows, "1704081600000", "1704096000000", 1)
	_, err := ReadCSV(strings.NewReader(csvWithRows(rows)), ReadOptions{})
	if err == nil || !strings.Contains(err.Error(), "unexpected interval") {
		t.Fatalf("ReadCSV() error = %v, want unexpected interval", err)
	}
}

func TestReadCSVExcludesOnlyExplicitTrailingUnconfirmed(t *testing.T) {
	rows := strings.Replace(validRows, "0.051,true", "0.051,false", 1)
	got, err := ReadCSV(strings.NewReader(csvWithRows(rows)), ReadOptions{ExcludeTrailingUnconfirmed: true})
	if err != nil {
		t.Fatalf("ReadCSV() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(candles) = %d, want 2 confirmed candles", len(got))
	}

	middle := strings.Replace(validRows, "0.0875,true", "0.0875,false", 1)
	if _, err := ReadCSV(strings.NewReader(csvWithRows(middle)), ReadOptions{ExcludeTrailingUnconfirmed: true}); err == nil || !strings.Contains(err.Error(), "not the final row") {
		t.Fatalf("middle unconfirmed row error = %v, want rejection", err)
	}
}

func TestReadCSVRejectsMultipleTrailingUnconfirmedRows(t *testing.T) {
	rows := strings.Replace(validRows, "0.0875,true", "0.0875,false", 1)
	rows = strings.Replace(rows, "0.051,true", "0.051,false", 1)
	_, err := ReadCSV(strings.NewReader(csvWithRows(rows)), ReadOptions{ExcludeTrailingUnconfirmed: true})
	if err == nil || !strings.Contains(err.Error(), "not the final row") {
		t.Fatalf("ReadCSV() error = %v, want rejection of non-final unfinished row", err)
	}
}

func TestReadCSVRejectsNoConfirmedCandles(t *testing.T) {
	rows := strings.Replace(validRows, "0.125,true", "0.125,false", 1)
	rows = strings.Replace(rows, "0.0875,true", "0.0875,false", 1)
	rows = strings.Replace(rows, "0.051,true", "0.051,false", 1)
	_, err := ReadCSV(strings.NewReader(csvWithRows(rows)), ReadOptions{ExcludeTrailingUnconfirmed: true})
	if err == nil {
		t.Fatal("ReadCSV() error = nil, want rejection")
	}
}

func TestWriteCSVRejectsSubsecondTimestamp(t *testing.T) {
	rows, err := ReadCSV(strings.NewReader(csvWithRows(validRows)), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	rows[0].OpenTime = rows[0].OpenTime.Add(time.Nanosecond)
	if err := WriteCSV(&bytes.Buffer{}, rows); err == nil || !strings.Contains(err.Error(), "not aligned") {
		t.Fatalf("WriteCSV() error = %v, want timestamp alignment rejection", err)
	}
}

func csvWithRows(rows string) string {
	return "timestamp_ms,open,high,low,close,volume,confirmed\n" + rows
}
