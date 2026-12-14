Region:     "global"
Datacenter: "dc1"
DataDir:    "/opt/data/nomad/data"
LogLevel:   "INFO"
BindAddr:   "0.0.0.0"
AdvertiseAddrs: {
	HTTP: "host.example.com"
	RPC:  "host.example.com"
	Serf: "host.example.com"
}
Server: {
	Enabled:         true
	BootstrapExpect: 3
}
ACL: Enabled: true
Telemetry: {
	PrometheusMetrics:        true
	DisableHostname:          true
	CollectionInterval:       "60s"
	PublishAllocationMetrics: true
	PublishNodeMetrics:       true
}
LeaveOnInt:     true
LeaveOnTerm:    true
EnableSyslog:   true
SyslogFacility: "LOCAL0"
Vault: JWTAuthPath: "jwt-cluster"
TLSConfig: {
	EnableRPC:            true
	VerifyServerHostname: true
	KeyFile:              "/opt/data/nomad/certs/server-key.pem"
}
