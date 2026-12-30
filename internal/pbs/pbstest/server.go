// Package pbstest imitates a Proxmox Backup Server. Its answers are from a real
// one, version 4.2.
package pbstest

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

const (
	TokenID = "magirack@pbs!rack"
	Secret  = "10f4513f-50da-4747-ab64-dc2d6b9d641c"
)

// Server answers a client that has the right token.
type Server struct {
	*httptest.Server
	mu      sync.Mutex
	answers map[string]string
	refused int
}

// Start needs a Close at the end.
func Start() *Server {
	server := &Server{answers: Answers(time.Now())}
	server.Server = httptest.NewTLSServer(http.HandlerFunc(server.answer))
	return server
}

// Set changes what the server says about a path. An empty answer forbids it.
func (s *Server) Set(path, answer string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[path] = answer
}

// Refused counts the requests without the right token.
func (s *Server) Refused() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refused
}

func (s *Server) Fingerprint() string {
	return certificate.Fingerprint(s.Certificate())
}

// Code is what the setup commands print.
func (s *Server) Code() string {
	return base64.StdEncoding.EncodeToString(fmt.Appendf(nil, "%s|%s|Result: {\n  \"tokenid\": %q,\n  \"value\": %q\n}\n",
		strings.TrimPrefix(s.URL, "https://"), strings.ToLower(s.Fingerprint()), TokenID, Secret))
}

func (s *Server) answer(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Header.Get("Authorization") != "PBSAPIToken="+TokenID+":"+Secret {
		s.refused++
		http.Error(w, "authentication failed", http.StatusUnauthorized)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api2/json/")
	if space := r.URL.Query().Get("ns"); space != "" {
		path += "?ns=" + space
	}
	answer, known := s.answers[path]
	switch {
	case !known:
		http.Error(w, "no such path", http.StatusNotFound)
	case answer == "":
		http.Error(w, "permission check failed", http.StatusForbidden)
	default:
		fmt.Fprintf(w, `{"data":%s}`, answer)
	}
}

// Answers describes a server with two stores. One of its jobs has failed, and
// then succeeded again.
func Answers(now time.Time) map[string]string {
	ago := func(duration time.Duration) int64 { return now.Add(-duration).Unix() }
	snapshot := func(kind, id string, age time.Duration, more string) string {
		return fmt.Sprintf(`{"backup-type":%q,"backup-id":%q,"backup-time":%d,"files":[{"filename":"root.pxar.didx","crypt-mode":"none","size":3000336}],"size":3000849,"owner":"maker@pbs","protected":false%s}`,
			kind, id, ago(age), more)
	}
	task := func(id, kind, subject string, age time.Duration, status string) string {
		return fmt.Sprintf(`{"upid":"UPID:vault:00000026:5C465FF8:%s:6B2F3258:%s:%s:root@pam:","node":"localhost","pid":38,"pstart":1548115960,"starttime":%d,"worker_type":%q,"worker_id":%q,"user":"root@pam","endtime":%d,"status":%q}`,
			id, kind, subject, ago(age), kind, subject, ago(age)+90, status)
	}
	const good, bad = `,"verification":{"upid":"UPID","state":"ok"}`, `,"verification":{"upid":"UPID","state":"failed"}`
	return map[string]string{
		"version": `{"release":"16","repoid":"3658e48486c8f1d3","version":"4.2"}`,
		"nodes/localhost/status": `{"cpu":0.25,"cpuinfo":{"cpus":24,"model":"Xeon","sockets":2},"current-kernel":{"machine":"x86_64","release":"6.17.13-2-pve","sysname":"Linux"},` +
			`"info":{"fingerprint":"46:f6"},"loadavg":[9.33,9.71,9.31],"memory":{"free":2035077120,"total":50601385984,"used":34656120832},"root":{"avail":25300684800,"total":25300692992,"used":8192},"uptime":15481209,"wait":0.002}`,
		"nodes/localhost/apt/update": `[{"Package":"proxmox-backup-server"},{"Package":"proxmox-backup-client"}]`,
		"nodes/localhost/disks/list": `[{"name":"sda","devpath":"/dev/sda","disk-type":"hdd","model":"WDC","serial":"WD-1","size":4000787030016,"status":"passed","used":"zfs","gpt":true,"wearout":null}]`,
		"nodes/localhost/services":   `[{"service":"proxmox-backup","name":"proxmox-backup","desc":"API","state":"running"},{"service":"postfix","name":"postfix","desc":"Mail","state":"failed"},{"service":"syslog","name":"syslog","desc":"Log","state":"dead"}]`,
		"nodes/localhost/rrd":        fmt.Sprintf(`[{"time":%d,"cpu":0.3,"netin":1000.0,"netout":2000.0},{"time":%d}]`, ago(2*time.Minute), ago(time.Minute)),
		"status/datastore-usage": fmt.Sprintf(`[{"store":"offsite","backend-type":"filesystem","mount-status":"nonremovable","total":2000,"used":500,"avail":1500,"history":[null,0.5],"gc-status":{"disk-bytes":0,"index-data-bytes":0,"upid":null}},`+
			`{"store":"main","comment":"The big one\nsecond line","backend-type":"filesystem","mount-status":"nonremovable","total":1000,"used":600,"avail":400,"estimated-full-date":%d,"gc-status":{"disk-bytes":100,"index-data-bytes":1250,"upid":"UPID"}}]`,
			now.Add(900*time.Hour).Unix()),
		"admin/datastore/main/namespace":    `[{"ns":""},{"ns":"office"}]`,
		"admin/datastore/offsite/namespace": `[{"ns":""}]`,
		"admin/datastore/main/groups": fmt.Sprintf(`[{"backup-type":"ct","backup-id":"101","backup-count":2,"last-backup":%d,"owner":"maker@pbs"},{"backup-type":"vm","backup-id":"99","backup-count":1,"last-backup":%d,"owner":"maker@pbs"}]`,
			ago(time.Hour), ago(48*time.Hour)),
		"admin/datastore/main/groups?ns=office": fmt.Sprintf(`[{"backup-type":"host","backup-id":"desk","backup-count":1,"last-backup":%d,"owner":"maker@pbs"}]`, ago(24*time.Hour)),
		// A copy of a machine in the other store.
		"admin/datastore/offsite/groups": fmt.Sprintf(`[{"backup-type":"vm","backup-id":"99","backup-count":1,"last-backup":%d,"owner":"maker@pbs"}]`, ago(48*time.Hour)),
		"admin/datastore/main/snapshots": "[" + snapshot("ct", "101", 25*time.Hour, `,"comment":"old name"`+good) + "," + snapshot("ct", "101", time.Hour, `,"comment":"photos"`) + "," +
			snapshot("vm", "99", 48*time.Hour, bad) + "]",
		"admin/datastore/main/snapshots?ns=office": "[" + snapshot("host", "desk", 24*time.Hour, "") + "]",
		"admin/datastore/offsite/snapshots":        "[]",
		"nodes/localhost/tasks": "[" + strings.Join([]string{
			fmt.Sprintf(`{"upid":"UPID:vault:1:2:9:3:backup:main\\x3act-101:maker@pbs:","node":"localhost","starttime":%d,"worker_type":"backup","worker_id":"main:ct/101","user":"maker@pbs"}`, ago(time.Minute)),
			task("8", "logrotate", "", time.Hour, "something broke"),
			task("7", "verificationjob", "main:v-1f2e3d4c", 2*time.Hour, "verification failed - please check the log for details"),
			task("6", "garbage_collection", "main", 3*time.Hour, "OK"),
			task("5", "garbage_collection", "main", 27*time.Hour, "store is full"),
			task("4", "prunejob", "offsite:keep", 4*time.Hour, "WARNINGS: 2"),
			task("3", "backup", "main:office:host/desk", 24*time.Hour, "OK"),
			task("2", "syncjob", "main:remote", 20*24*time.Hour, "connection refused"),
		}, ",") + "]",
	}
}
