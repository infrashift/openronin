# Test certificates

The `ronin tls` commands make the certificates for TLS. Without options, they make valid certificates with the default settings.
These commands made the test certificates in this directory.

| File                             | Description               |
|----------------------------------|---------------------------|
| `ronin-agent-ca.pem`             | CA certificate            |
| `ronin-agent-ca-key.pem`         | CA Key                    |
| `regionFoo-client-ronin.pem`     | Agent cert for foo region |
| `regionFoo-client-ronin-key.pem` | Agent key for  foo region  |
| `bad-agent-ca.pem`               | CA cert for bad region    |
| `bad-agent-ca-key.pem`           | CA key for bad region     |
| `badRegion-client-bad.pem`       | Agent cert for bad region |
| `badRegion-client-bad-key.pem`   | Agent key for  bad region  |
| `global-*.pem`                   | For global region         |
| `whitespace-agent-ca.pem`        | For whitespace test       |

## Make self-signed certificates with ronin tls

```sh

# Generate CA certificate and key.
ronin tls ca create

# Generate certificates and keys with default values.
# 1. Generate server certificate with default values
# 2. Generate client certificate with default values
ronin tls cert create -server
ronin tls cert create -client

# Generate certificates and keys for region regionFoo.
# 1. Generate server certificate for region regionFoo
# 2. Generate client certificate for region regionFoo
ronin tls cert create -server -region regionFoo
ronin tls cert create -client -region regionFoo
```


## Generating additional self-signed certs for testing tls misconfiguration 

These certificates are used to test incorrect tls configuration.
They are valid certificates but issued from a different CA

```sh

# Generate CA certificate and key.
ronin tls ca create -name-constraint=true -domain bad

# Generate certificates and keys for region badRegion.
# 1. Generate server certificate for region badRegion
# 2. Generate client certificate for region badRegion
ronin tls cert create -server -region badRegion -domain=bad
ronin tls cert create -client -region badRegion -domain=bad
```

## Generate CA for whitespace test

You will need to edit the pem file to add some whitespace after the 
-----END CERTIFICATE----- line 

```sh

# Generate CA certificate and key.
ronin tls ca create -name-constraint=true -domain whitespace
```
## OpenRonin: certificate lifetime and names

The first certificates in this directory were not valid after May 2024.
OpenRonin made new certificates on 2026-12-09 with the commands above.
On 2026-12-11, the rename made them again with `ronin tls`, for the TLS domain `ronin`.
Each command also had `-days 36500`, so the certificates stay valid until 2126.
The two custom certificate authorities also had these flags:
`-common-name=OpenRonin-Test-CA -country=US -organization=OpenRonin -organizational-unit=Test`.
