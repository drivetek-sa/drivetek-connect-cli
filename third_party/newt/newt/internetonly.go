package newt

// Drivetek: internet-only mode, for a device that offers itself as an exit
// node. Not in upstream; see ../DRIVETEK-PATCH.md. What clients may reach is
// decided in ../netstack2/egress.go; this file turns off everything else the
// server could ask of a site connector.

// internetOnlyMessages are the server messages this mode acts on: the tunnel
// itself, the clients' peers and their forwarding rules. A message type that
// isn't here has no handler, so one a later version adds stays off too.
var internetOnlyMessages = []string{
	"newt/error",
	"newt/ping/exitNodes",
	"newt/sync",
	"newt/wg/connect",
	"newt/wg/reconnect",
	"newt/wg/restart",
	"newt/wg/terminate",
	"newt/wg/subnets/add",
	"newt/wg/subnets/remove",
	"newt/wg/subnets/update",
	"newt/wg/receive-config",
	"newt/wg/peer/add",
	"newt/wg/peer/remove",
	"newt/wg/peer/update",
	"newt/wg/targets/add",
	"newt/wg/targets/remove",
	"newt/wg/targets/update",
}

// internetOnlyConfig turns off what this mode doesn't offer, whatever the
// flags, environment or config file say.
func internetOnlyConfig(cfg Config) Config {
	cfg.DisableClients = false
	cfg.DisableSSH = true
	cfg.UseNativeInterface = false
	cfg.UseNativeMainInterface = false
	cfg.BlueprintFile = ""
	cfg.ProvisioningBlueprintFile = ""
	cfg.UpdownScript = ""
	cfg.DockerSocket = ""
	cfg.Kubernetes = false
	return cfg
}

func internetOnlyWgData(d WgData) WgData {
	d.Targets = TargetsByType{}
	d.HealthCheckTargets = nil
	d.BrowserGatewayTargets = nil
	return d
}

func internetOnlySyncData(d SyncData) SyncData {
	d.Targets = TargetsByType{}
	d.HealthCheckTargets = nil
	d.BrowserGatewayTargets = nil
	d.Certs = nil
	d.ClientIdentities = nil
	return d
}
