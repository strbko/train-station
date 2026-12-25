package candles

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validRows = `1704067200000,42000,42300,41800,42100,0.125,true
1704081600000,42100,42550,42050,42400,0.0875,true
1704096000000,42400,42600,42200,42350,0.051,true
`

func TestReadWriteRoundTrip(t *testing.T) {
	fixturePath := filepath.Join("testdata", "synthetic_valid.csv")
	input, err := os.ReadFile(fixturePath)
	require.NoError(t, err)
	want, err := ReadCSV(bytes.NewReader(input), ReadOptions{})
	require.NoError(t, err)

	var output bytes.Buffer
	require.NoError(t, WriteCSV(&output, want))
	got, err := ReadCSV(&output, ReadOptions{})
	require.NoError(t, err)
	assert.Equal(t, want, got)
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
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestReadCSVRejectsUnexpectedGap(t *testing.T) {
	rows := strings.Replace(validRows, "1704081600000", "1704096000000", 1)
	_, err := ReadCSV(strings.NewReader(csvWithRows(rows)), ReadOptions{})
	require.ErrorContains(t, err, "unexpected interval")
}

func TestReadCSVExcludesOnlyExplicitTrailingUnconfirmed(t *testing.T) {
	rows := strings.Replace(validRows, "0.051,true", "0.051,false", 1)
	got, err := ReadCSV(strings.NewReader(csvWithRows(rows)), ReadOptions{ExcludeTrailingUnconfirmed: true})
	require.NoError(t, err)
	assert.Len(t, got, 2)

	middle := strings.Replace(validRows, "0.0875,true", "0.0875,false", 1)
	_, err = ReadCSV(strings.NewReader(csvWithRows(middle)), ReadOptions{ExcludeTrailingUnconfirmed: true})
	require.ErrorContains(t, err, "not the final row")
}

func TestReadCSVRejectsMultipleTrailingUnconfirmedRows(t *testing.T) {
	rows := strings.Replace(validRows, "0.0875,true", "0.0875,false", 1)
	rows = strings.Replace(rows, "0.051,true", "0.051,false", 1)
	_, err := ReadCSV(strings.NewReader(csvWithRows(rows)), ReadOptions{ExcludeTrailingUnconfirmed: true})
	require.ErrorContains(t, err, "not the final row")
}

func TestReadCSVRejectsNoConfirmedCandles(t *testing.T) {
	rows := strings.Replace(validRows, "0.125,true", "0.125,false", 1)
	rows = strings.Replace(rows, "0.0875,true", "0.0875,false", 1)
	rows = strings.Replace(rows, "0.051,true", "0.051,false", 1)
	_, err := ReadCSV(strings.NewReader(csvWithRows(rows)), ReadOptions{ExcludeTrailingUnconfirmed: true})
	require.Error(t, err)
}

func TestWriteCSVRejectsSubsecondTimestamp(t *testing.T) {
	rows, err := ReadCSV(strings.NewReader(csvWithRows(validRows)), ReadOptions{})
	require.NoError(t, err)
	rows[0].OpenTime = rows[0].OpenTime.Add(time.Nanosecond)
	require.ErrorContains(t, WriteCSV(&bytes.Buffer{}, rows), "not aligned")
}

func csvWithRows(rows string) string {
	return "timestamp_ms,open,high,low,close,volume,confirmed\n" + rows
}
