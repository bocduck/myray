#myray nginx ip cert self signed

sudo apt install nginx -y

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

#openssl x509 -in /etc/nginx/ipv4.crt -noout -text
#openssl x509 -in /etc/nginx/ipv6.crt -noout -text

export MYRAY_IPV4_SHA256=$(openssl x509 -in /etc/nginx/ipv4.crt -noout -fingerprint -sha256 | cut -d= -f2 | tr -d ':' | tr 'A-F' 'a-f')
export MYRAY_IPV6_SHA256=$(openssl x509 -in /etc/nginx/ipv6.crt -noout -fingerprint -sha256 | cut -d= -f2 | tr -d ':' | tr 'A-F' 'a-f')
echo $MYRAY_IPV4_SHA256
echo $MYRAY_IPV6_SHA256

echo "
server_tokens off;

root /var/www/html;
index index.html index.htm index.nginx-debian.html;
location /${MYRAY_RAND} {
 proxy_http_version 1.1;
 proxy_set_header Upgrade websocket;
 proxy_set_header Connection Upgrade;
 proxy_read_timeout 2d;
 proxy_send_timeout 2d;
 proxy_pass http://unix:/tmp/myray:;
 access_log off;
}

ssl_protocols TLSv1.2 TLSv1.3;
ssl_ciphers ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-RSA-AES128-GCM-SHA256:ECDHE-ECDSA-AES256-GCM-SHA384:ECDHE-RSA-AES256-GCM-SHA384:ECDHE-ECDSA-CHACHA20-POLY1305:ECDHE-RSA-CHACHA20-POLY1305;
ssl_prefer_server_ciphers off;
ssl_session_timeout 1d;
ssl_session_cache shared:MozSSL:10m;
" > /etc/nginx/snippets/myray.conf

echo "
server{
 listen 0.0.0.0:443 ssl;
 ssl_certificate /etc/nginx/ipv4.crt;
 ssl_certificate_key /etc/nginx/ipv4.key;
 include /etc/nginx/snippets/myray.conf;
}

server{
 listen [::]:443 ssl;
 ssl_certificate /etc/nginx/ipv6.crt;
 ssl_certificate_key /etc/nginx/ipv6.key;
 include /etc/nginx/snippets/myray.conf;
}" > /etc/nginx/sites-enabled/myray

cd ~
rm -rf myray
mkdir myray
cd myray

if [[ "$(uname -m)" == 'aarch64' ]]; then curl -Lo myray https://raw.githubusercontent.com/bocduck/myray/refs/heads/main/linux_arm64 ; else curl -Lo myray https://raw.githubusercontent.com/bocduck/myray/refs/heads/main/linux_amd64 ; fi
chmod +x myray

echo "
pkill myray
cd ~/myray
rm -f /tmp/myray
nohup ./myray -s unix//tmp/myray -path /${MYRAY_RAND} >/dev/null 2>&1 &
sleep 1
chmod 777 /tmp/myray
" > run
chmod +x run

echo "vless://00000000-0000-0000-0000-000000000000@${MYRAY_IPV4}:443?security=tls&type=httpupgrade&path=%2F${MYRAY_RAND}&sni=${MYRAY_IPV4}&pcs=${MYRAY_IPV4_SHA256}&udp=0"

echo "vless://00000000-0000-0000-0000-000000000000@[${MYRAY_IPV6}]:443?security=tls&type=httpupgrade&path=%2F${MYRAY_RAND}&sni=${MYRAY_IPV6}&pcs=${MYRAY_IPV6_SHA256}&udp=0"

systemctl enable --now nginx
systemctl restart nginx

cd ~
myray/run
