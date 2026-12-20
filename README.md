Legal Disclaimer

Export/import and/or use of cryptography software, cryptographic hooks, or technical details about cryptography may be restricted in some parts of the world.
It is your responsibility to determine the legal status of your usage or participation.

**This is AI work,use with caution**

# Go VLESS HTTPUpgrade Server

>...

## Usage - Quick Start
Quick start with free IPv4 & IPv6 cert if you don't have a domain name
1. Copy&Paste following commands to your Linux VPS
```
curl https://raw.githubusercontent.com/bocduck/myray/refs/heads/main/install.sh | bash
```
2. Copy output vless:// URL to your client software.

3. ✅All done!

Known work client software:

https://github.com/bocduck/myrayc

https://github.com/XTLS/xray-core

macOS iOS iPadOS - App Store - Shadowrocket
## Usage - Manual
### Setup Caddy Web TLS Reverse Proxy
Caddyfile
```
YOUR_SERVER_DOMAIN_OR_IP {
 handle /secret_path {
  reverse_proxy unix/@myray
 }
}
```
You may want replace secret_path with real secret, generate one using the code below
```
openssl rand 24 | basenc --base64url | tr -d =
```
### Run Server
```
curl -o myray https://raw.githubusercontent.com/bocduck/myray/refs/heads/main/linux_amd64

chmod +x myray

nohup ./myray -s unix/@myray -path /secret_path >/dev/null 2>&1 &
```
### Client Connect URL example
```
vless://00000000-0000-0000-0000-000000000000@example.com:443?security=tls&type=httpupgrade&path=%2Fsecret_path&sni=example.com&udp=0
```
## Build
```
mkdir myray
cd myray
curl -OL https://raw.githubusercontent.com/bocduck/myray/refs/heads/main/main.go
go mod init myray
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w"
```
