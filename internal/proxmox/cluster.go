package proxmox

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/Mati-l33t/magirack/internal/certificate"
)

const (
	rootCertificate   = "pve-root-ca.pem"
	nodeCertificate   = "pve-ssl.pem"
	customCertificate = "pveproxy-ssl.pem"

	// Proxmox uses codes of its own for failures between two members.
	firstProxyError = 595
	lastProxyError  = 599
)

var errNoNodes = errors.New("the API did not list any node")

// Member is a server of a cluster. A server without a cluster is its own only member.
type Member struct {
	Name string `json:"name"`
	// Address is the IP address that the other members use.
	Address string `json:"address"`
	// Fingerprint belongs to the certificate of its API, or is empty when unknown.
	Fingerprint string `json:"fingerprint"`
}

// Cluster is what a server knows about itself and the members of its cluster.
type Cluster struct {
	// Name is empty for a server without a cluster.
	Name  string
	Nodes []Node
}

type Node struct {
	Name    string
	Address string
	Online  bool
	// Local is true for the node that answered.
	Local bool
}

type clusterEntry struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Address string `json:"ip"`
	ID      Number `json:"nodeid"`
	Local   Number `json:"local"`
	Online  Number `json:"online"`
}

// Cluster lists the nodes in the order in which they joined.
func (c *Client) Cluster(ctx context.Context) (Cluster, error) {
	var entries []clusterEntry
	if err := c.get(ctx, "/cluster/status", nil, &entries); err != nil {
		return Cluster{}, err
	}
	slices.SortFunc(entries, func(a, b clusterEntry) int {
		return cmp.Or(cmp.Compare(a.ID.Value, b.ID.Value), strings.Compare(a.Name, b.Name))
	})
	var cluster Cluster
	for _, entry := range entries {
		switch entry.Type {
		case "cluster":
			cluster.Name = entry.Name
		case "node":
			local := entry.Local.Value == 1
			// The node that answers is online, whatever it says about itself.
			cluster.Nodes = append(cluster.Nodes, Node{entry.Name, entry.Address, local || entry.Online.Value == 1, local})
		}
	}
	if len(cluster.Nodes) == 0 {
		return Cluster{}, errNoNodes
	}
	return cluster, nil
}

// Identify returns the fingerprints of two certificates of a node: the one that
// is the same for the whole cluster and never changes, and the one of its API.
func (c *Client) Identify(ctx context.Context, node string) (identity, fingerprint string, err error) {
	certificates, err := c.Certificates(ctx, node)
	found := map[string]string{}
	for _, certificate := range certificates {
		found[certificate.File] = certificate.Fingerprint
	}
	return found[rootCertificate], cmp.Or(found[customCertificate], found[nodeCertificate]), err
}

// Through returns the connection that reaches the same cluster through one of
// its members. The members share their tokens.
func (c Connection) Through(member Member) Connection {
	c.URL = "https://" + net.JoinHostPort(member.Address, defaultPort)
	c.Fingerprint = member.Fingerprint
	return c
}

// Unreachable tells whether an error may be gone when another member of the
// cluster is asked.
func Unreachable(err error) bool {
	var network net.Error
	var status StatusError
	return errors.As(err, &network) || errors.Is(err, certificate.ErrChanged) || errors.Is(err, context.DeadlineExceeded) ||
		errors.As(err, &status) && status.Code >= http.StatusInternalServerError
}

// Unreachable is true when one member of a cluster could not reach another.
func (e StatusError) Unreachable() bool {
	return e.Code >= firstProxyError && e.Code <= lastProxyError
}
