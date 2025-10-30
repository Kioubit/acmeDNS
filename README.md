# acme DNS

A simple and lightweight DNS server for serving DNS-01 ACME challenges. This server allows you to obtain SSL/TLS certificates using the DNS-01 challenge method without requiring API access to your primary DNS provider.

## Overview

This DNS server is designed to handle ACME DNS-01 challenges by:
- Responding to TXT record queries for `_acme-challenge.<your-domain>`
- Reading challenge tokens from a file that your ACME client writes to
- Supporting multiple simultaneous challenges
- Running on both UDP and TCP protocols

**Recommended Usage**: Start the DNS server on-demand via systemd when certificates are being issued/renewed. This is more efficient than running the server continuously, as DNS challenges are only needed during certificate operations.

## How It Works

1. Set up an NS record in your primary DNS pointing `_acme-challenge.<your-domain>` to this server
2. Your ACME client triggers a systemd hook to start the DNS server
3. The ACME client writes challenge tokens to a file
4. The ACME CA queries `_acme-challenge.<your-domain>` for TXT records
5. This server responds with the challenge tokens from the file
6. After validation, your ACME client stops the DNS server and cleans up

## Prerequisites

- Go 1.16 or higher
- Root/sudo access to bind to port 53 (or use a port ≥1024 with a reverse proxy)
- A server with a public IP address
- DNS access to create NS records
- systemd (for recommended on-demand operation)

## Installation

```bash
# Clone the repository
git clone <your-repo-url>
cd acme-dns

# Build using the Makefile
make release

# Install system-wide
sudo cp bin/acmeDNS /usr/local/bin/

# Clean build artifacts
make clean
```

## Usage

### Basic Usage

```bash
# Run with default settings
sudo acmeDNS -zone example.com

# Run with custom settings
sudo acmeDNS \
  -zone example.com \
  -listen :53 \
  -challenge-file /var/acme/challenges.txt \
  -ttl 60
```

### Command Line Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-listen` | `:53` | Address and port to listen on |
| `-zone` | `example.com` | Your authoritative zone/domain |
| `-challenge-file` | `/tmp/acme_challenge.txt` | Path to the challenge token file |
| `-ttl` | `300` | TTL for DNS records (in seconds) |
| `-no-log` | `false` | Disable detailed logging |

## DNS Setup

Add an NS record to your primary DNS:

```
_acme-challenge.example.com.  IN  NS  ns.example.com.
```

Where `ns.example.com` points to the server running acme-dns.

## Recommended Setup: On-Demand with systemd

This is the most efficient way to run acme-dns, as the server only runs during certificate operations.

### 1. Create systemd Service

Create `/etc/systemd/system/acme-dns.service`:

```ini
[Unit]
Description=ACME DNS Challenge Server
After=network.target

[Service]
Type=simple
User=root
ExecStart=/usr/local/bin/acmeDNS -zone example.com -challenge-file /var/acme/challenges.txt
Restart=no

[Install]
WantedBy=multi-user.target
```

Reload systemd:
```bash
sudo systemctl daemon-reload
```

### 2. Integration with ACME Clients

#### Certbot (Manual Hook Scripts)

Create authentication hook (`/etc/letsencrypt/auth-hook.sh`):

```bash
#!/bin/bash
CHALLENGE_FILE="/var/acme/challenges.txt"

# Start the DNS server
systemctl start acme-dns

# Wait for server to be ready
sleep 2

# Add the challenge token
printf "%s\n" "$CERTBOT_VALIDATION" >> "$CHALLENGE_FILE"

# Give DNS time to propagate
sleep 5
```

Create cleanup hook (`/etc/letsencrypt/cleanup-hook.sh`):

```bash
#!/bin/bash
CHALLENGE_FILE="/var/acme/challenges.txt"

# Clear the challenge file
> "$CHALLENGE_FILE"

# Stop the DNS server (efficient - server only runs when needed)
systemctl stop acme-dns
```

Make them executable:
```bash
chmod +x /etc/letsencrypt/auth-hook.sh
chmod +x /etc/letsencrypt/cleanup-hook.sh
```

Request certificate:
```bash
certbot certonly \
  --manual \
  --preferred-challenges dns \
  --manual-auth-hook /etc/letsencrypt/auth-hook.sh \
  --manual-cleanup-hook /etc/letsencrypt/cleanup-hook.sh \
  -d example.com \
  -d *.example.com
```

#### acme.sh

Create DNS hook script (`~/.acme.sh/dnsapi/dns_acme_local.sh`):

```bash
#!/usr/bin/env sh

CHALLENGE_FILE="/var/acme/challenges.txt"

dns_acme_local_add() {
  fulldomain=$1
  txtvalue=$2
  
  # Start DNS server
  systemctl start acme-dns
  sleep 2
  
  # Add challenge
  printf "%s\n" "$txtvalue" >> "$CHALLENGE_FILE"
  sleep 5
  
  return 0
}

dns_acme_local_rm() {
  fulldomain=$1
  txtvalue=$2
  
  # Clear challenges
  > "$CHALLENGE_FILE"
  
  # Stop DNS server
  systemctl stop acme-dns
  
  return 0
}
```

Use with acme.sh:
```bash
acme.sh --issue --dns dns_acme_local -d example.com -d *.example.com
```

## Alternative: Continuous Operation

If you prefer to run the server continuously:

### systemd Service (Always Running)

Modify the service file to enable restart:

```ini
[Unit]
Description=ACME DNS Challenge Server
After=network.target

[Service]
Type=simple
User=root
ExecStart=/usr/local/bin/acmeDNS -zone example.com -challenge-file /var/acme/challenges.txt
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
```

Enable and start:
```bash
sudo systemctl enable acme-dns
sudo systemctl start acme-dns
sudo systemctl status acme-dns
```

Hook scripts would only manage the challenge file:

```bash
# auth-hook.sh
printf "%s\n" "$CERTBOT_VALIDATION" >> "/var/acme/challenges.txt"
sleep 2

# cleanup-hook.sh
> "/var/acme/challenges.txt"
```

## Testing

Test DNS resolution:

```bash
# Start the server
sudo systemctl start acme-dns

# Add a test token
echo "test-token-12345" > /var/acme/challenges.txt

# Query the DNS server
dig @localhost _acme-challenge.example.com TXT

# Or using nslookup
nslookup -type=TXT _acme-challenge.example.com localhost

# Check server status
sudo systemctl status acme-dns

# Stop the server
sudo systemctl stop acme-dns
```

## Security Considerations

- Restrict file system access to the challenge file
- Consider using a non-privileged port (>1024) with iptables redirect or a reverse proxy
- The on-demand approach reduces attack surface by only running when needed
