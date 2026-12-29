// Package shop holds the catalog of the upgrades. Names and descriptions live
// in the translation files of the frontend.
package shop

const (
	AliasPack = "alias-pack"
	Sidecar   = "sidecar-bit"
	Codex     = "codex"
	DiffLens  = "diff-lens"

	ReadinessShield = "readiness-shield"
	LivenessRespawn = "liveness-respawn"
	EventRadar      = "event-radar"
	HPAOverdrive    = "hpa-overdrive"
	GoldenSignals   = "golden-signals"
	TimeMachine     = "time-machine"
	PriorityVIP     = "priority-vip"
)

type Upgrade struct {
	ID    string `json:"id"`
	Price int    `json:"price"` // millicores
}

// Catalog is what the shop sells. A test keeps the economy balanced.
var Catalog = []Upgrade{
	{AliasPack, 150},
	{Sidecar, 300},
	{Codex, 300},
	{DiffLens, 600},
	{ReadinessShield, 800},
	{LivenessRespawn, 1000},
	{EventRadar, 1200},
	{PriorityVIP, 1500},
	{HPAOverdrive, 1800},
	{GoldenSignals, 2000},
	{TimeMachine, 2350},
	{"skin-crt", 750},
	{"skin-distroless", 750},
	{"skin-monolith", 750},
	{"skin-friday", 750},
}

// Find returns an upgrade on sale.
func Find(id string) (Upgrade, bool) {
	for _, u := range Catalog {
		if u.ID == id {
			return u, true
		}
	}
	return Upgrade{}, false
}
