package newt

import "time"

// Config holds all runtime configuration for a Newt instance.
type Config struct {
	// Build info
	Version      string
	Platform     string
	Agent        string
	AgentVersion string

	// Logging
	LogLevel string

	// Connection
	Endpoint        string
	ID              string
	Secret          string
	ProvisioningKey string
	NewtName        string
	ConfigFile      string

	// Network
	MTU                     int
	DNS                     string
	InterfaceName           string
	Port                    uint16
	UseNativeInterface      bool
	UseNativeMainInterface  bool
	NativeMainInterfaceName string
	NoCloud                 bool
	PreferEndpoint          string
	LocalEndpointInterfaces []string
	// LocalEndpoints are extra IPs (or IP:port) where this site can be
	// reached, advertised alongside the auto-discovered local endpoints.
	// A bare IP uses the WireGuard listen port.
	LocalEndpoints []string

	// Timing
	PingInterval        time.Duration
	PingTimeout         time.Duration
	UDPProxyIdleTimeout time.Duration

	// Features
	DisableClients            bool
	DisableSSH                bool
	EnableTCPRACK             bool
	EnforceHealthcheckCert    bool
	HealthFile                string
	BlueprintFile             string
	ProvisioningBlueprintFile string
	UpdownScript              string

	// InternetOnly (Drivetek) runs Newt as a device's exit node: clients
	// reach public internet addresses only, and nothing else a site
	// connector does is available. See internetonly.go.
	InternetOnly bool

	// Docker
	DockerSocket                   string
	DockerEnforceNetworkValidation bool

	// Kubernetes
	Kubernetes             bool
	KubernetesNamespace    string
	KubernetesOwnNamespace bool
	Kubeconfig             string

	// Auth daemon
	AuthDaemonKey                    string
	AuthDaemonPrincipalsFile         string
	AuthDaemonCACertPath             string
	AuthDaemonGenerateRandomPassword bool

	// TLS (mTLS)
	TLSClientCert string
	TLSClientKey  string
	TLSClientCAs  []string
	TLSPrivateKey string

	// Metrics/observability
	MetricsEnabled    bool
	OTLPEnabled       bool
	AdminAddr         string
	Region            string
	MetricsAsyncBytes bool
	PprofEnabled      bool

	// Callbacks
	OnRestart func() error
	// OnRejected (Drivetek) is called when the server no longer accepts the
	// credentials; Newt then stops asking (websocket.Client.OnRejected).
	OnRejected func(reason string)
}
