// Package gossip builds an encrypted hashicorp/memberlist (SWIM-based
// membership) instance with the security settings that are easy to forget.
//
// Verified against github.com/hashicorp/memberlist v0.7.0 source:
// config.go:302 DefaultLANConfig() *Config (BindPort/AdvertisePort 7946,
// GossipVerifyIncoming/Outgoing true, SecretKey nil); config.go:190
// SecretKey []byte ("16, 24, or 32 bytes to select AES-128, AES-192, or
// AES-256"); config.go:43 BindAddr; config.go:208 Events EventDelegate; config.go:227 Logger;
// memberlist.go:248 Create(*Config); :270 Join([]string) (int, error);
// :608 Members(); :649 Leave(timeout); :733 Shutdown().
//
// The default config has SecretKey nil, which means gossip is unencrypted
// and unauthenticated: anyone who can reach UDP/TCP 7946 can join the
// cluster or forge member state. New refuses to build without a key.
package gossip

import (
	"log"

	"github.com/hashicorp/memberlist"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/swim"
)

// Config is what the caller must decide.
type Config struct {
	Name     string // unique node name
	BindAddr string // interface address; never 0.0.0.0 on a multi-homed host
	Port     int    // default 7946
	Key      []byte // 16, 24 or 32 bytes from a secrets store
	Events   memberlist.EventDelegate
	Logger   *log.Logger // injected; memberlist logs to stderr otherwise
}

// New creates (and starts) a memberlist with encryption enforced both ways.
func New(c Config) (*memberlist.Memberlist, error) {
	if err := swim.ValidateKey(c.Key); err != nil {
		return nil, err
	}
	mc := memberlist.DefaultLANConfig()
	mc.Name = c.Name
	if c.BindAddr != "" {
		mc.BindAddr = c.BindAddr
	}
	if c.Port != 0 {
		mc.BindPort, mc.AdvertisePort = c.Port, c.Port
	}
	mc.SecretKey = c.Key
	mc.GossipVerifyIncoming = true
	mc.GossipVerifyOutgoing = true
	mc.Events = c.Events
	if c.Logger != nil {
		mc.Logger = c.Logger
	}
	return memberlist.Create(mc)
}
