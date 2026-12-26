#myray ip cert self signed

cd ~
rm -rf myray
mkdir myray
cd myray

export MYRAY_IPV4=$(curl -s4 ip.sb)
export MYRAY_IPV6=$(curl -s6m 5 ip.sb)
export MYRAY_RAND=$(openssl rand 24 | basenc --base64url | tr -d =)

openssl req -x509 \
  -newkey ec \
  -pkeyopt ec_paramgen_curve:secp384r1 \
  -sha384 \
  -keyout ipv4.key \
  -out ipv4.crt \
  -days 3650 \
  -nodes \
  -subj "/CN=${MYRAY_IPV4}" \
  -addext "keyUsage=critical,digitalSignature" \
  -addext "extendedKeyUsage=serverAuth" \
  -addext "basicConstraints=critical,CA:FALSE" \
  -addext "authorityKeyIdentifier=keyid:always" \
  -addext "subjectKeyIdentifier=none" \
  -addext "subjectAltName=critical,IP:${MYRAY_IPV4}" \
  -addext "certificatePolicies=2.23.140.1.2.1"

openssl req -x509 \
  -newkey ec \
  -pkeyopt ec_paramgen_curve:secp384r1 \
  -sha384 \
  -keyout ipv6.key \
  -out ipv6.crt \
  -days 3650 \
  -nodes \
  -subj "/CN=${MYRAY_IPV6}" \
  -addext "keyUsage=critical,digitalSignature" \
  -addext "extendedKeyUsage=serverAuth" \
  -addext "basicConstraints=critical,CA:FALSE" \
  -addext "authorityKeyIdentifier=keyid:always" \
  -addext "subjectKeyIdentifier=none" \
  -addext "subjectAltName=critical,IP:${MYRAY_IPV6}" \
  -addext "certificatePolicies=2.23.140.1.2.1"

#openssl x509 -in ipv4.crt -noout -text
#openssl x509 -in ipv6.crt -noout -text

export MYRAY_IPV4_SHA256=$(openssl x509 -in ipv4.crt -noout -fingerprint -sha256 | cut -d= -f2 | tr -d ':' | tr 'A-F' 'a-f')
export MYRAY_IPV6_SHA256=$(openssl x509 -in ipv6.crt -noout -fingerprint -sha256 | cut -d= -f2 | tr -d ':' | tr 'A-F' 'a-f')
echo $MYRAY_IPV4_SHA256
echo $MYRAY_IPV6_SHA256

if [[ "$(uname -m)" == 'aarch64' ]]; then curl -Lo myray https://raw.githubusercontent.com/bocduck/myray/refs/heads/main/linux_arm64 ; else curl -Lo myray https://raw.githubusercontent.com/bocduck/myray/refs/heads/main/linux_amd64 ; fi
chmod +x myray
sudo setcap cap_net_bind_service=+ep ./myray

echo "
pkill myray
cd ~/myray
nohup ./myray -s tcp4/:443 --tls-cert ipv4.crt --tls-key ipv4.key -path /${MYRAY_RAND} >/dev/null 2>&1 &
nohup ./myray -s tcp6/:443 --tls-cert ipv6.crt --tls-key ipv6.key -path /${MYRAY_RAND} >/dev/null 2>&1 &
" > run
chmod +x run

echo "vless://00000000-0000-0000-0000-000000000000@${MYRAY_IPV4}:443?security=tls&type=httpupgrade&path=%2F${MYRAY_RAND}&sni=${MYRAY_IPV4}&pcs=${MYRAY_IPV4_SHA256}&udp=0"

echo "vless://00000000-0000-0000-0000-000000000000@[${MYRAY_IPV6}]:443?security=tls&type=httpupgrade&path=%2F${MYRAY_RAND}&sni=${MYRAY_IPV6}&pcs=${MYRAY_IPV6_SHA256}&udp=0"

cd ~
myray/run
