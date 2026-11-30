package filter_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/filter"
)

// benchmarkRecords builds the records of 1,000 clients of the same shape.
func benchmarkRecords(b *testing.B) []map[string]any {
	b.Helper()

	records := make([]map[string]any, 0, 1000)

	for index := range 1000 {
		record, recordErr := filter.Record(device{
			Name:        fmt.Sprintf("Client %d iPhone", index),
			Type:        []string{"WIRELESS", "WIRED"}[index%2],
			IP:          fmt.Sprintf("192.168.%d.%d", index%4, index%250+1),
			VLAN:        index % 40,
			RxBytes:     int64(index) * 3_000_000,
			TxRateBps:   int64(index) * 1_000_000,
			UptimeText:  "3h0m0s",
			ConnectedAt: time.Date(2026, 11, 30, 9, 30, 0, 0, time.UTC),
			Uplink:      uplink{DeviceName: "Living Room AP", PortIdx: index % 24},
			Ports:       []port{{Name: "wan", SpeedMb: 2500}, {Name: "lan-1", SpeedMb: 1000}},
			Tags:        []string{"guest", "phone"},
		})
		if recordErr != nil {
			b.Fatalf("Record failed: %v", recordErr)
		}

		record["uptime"] = time.Duration(index) * time.Minute
		records = append(records, record)
	}

	return records
}

// BenchmarkMatch filters 1,000 records per iteration with a filter that
// exercises every kind of term: text, numbers with units, a nested path, a
// list, an IP address, a duration and a field spelled unlike its key.
func BenchmarkMatch(b *testing.B) {
	records := benchmarkRecords(b)

	parsed, parseErr := filter.Parse("type=WIRELESS, rx_bytes>1GB, name~iphone, uplink.device-name^=living, ports.speed_mb>=2500, ip>=192.168.1.10, uptime>2h, tags!=iot")
	if parseErr != nil {
		b.Fatalf("Parse failed: %v", parseErr)
	}

	b.ReportAllocs()
	b.ResetTimer()

	matched := 0

	for range b.N {
		matched = 0

		for _, record := range records {
			if parsed.Match(record) {
				matched++
			}
		}
	}

	if matched == 0 {
		b.Fatal("the benchmark filter matched nothing")
	}
}
