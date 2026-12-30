package nas

import "testing"

func TestLimit(t *testing.T) {
	report := Report{Containers: make([]Container, mostOfAKind+5), Disks: make([]Disk, 3), Log: make([]LogLine, mostLines+5)}
	report.Limit()
	if len(report.Containers) != mostOfAKind || len(report.Disks) != 3 || len(report.Log) != mostLines || report.Machines != nil {
		t.Errorf("%d containers, %d disks and %d lines", len(report.Containers), len(report.Disks), len(report.Log))
	}
}
