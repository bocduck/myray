package main

import (
	"bufio"
	"crypto/tls"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
)

var listenPath string

var HTTP101 = []byte("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
var HTTP404 = []byte("HTTP/1.1 404 Not Found\r\nContent-Type: text/html\r\nContent-Length: 146\r\n\r\n<html>\r\n<head><title>404 Not Found</title></head>\r\n<body>\r\n<center><h1>404 Not Found</h1></center>\r\n<hr><center>nginx</center>\r\n</body>\r\n</html>\r\n")

func main() {
	var listenNetwork string
	var listenAddress string
	var tlsCert string
	var tlsKey string
	flag.StringVar(&listenAddress, "s", "127.0.0.1:8080", "Listen address")
	flag.StringVar(&listenPath, "path", "/", "Listen path, start with /")
	flag.StringVar(&tlsCert, "tls-cert", "", "TLS cert")
	flag.StringVar(&tlsKey, "tls-key", "", "TLS key")
	flag.Parse()

	// use "tcp6, tcp4" to prevent default dual stack behavior
	if addr, ok := strings.CutPrefix(listenAddress, "unix/"); ok {
		listenAddress, listenNetwork = addr, "unix"
	} else if addr, ok := strings.CutPrefix(listenAddress, "tcp6/"); ok {
		listenAddress, listenNetwork = addr, "tcp6"
	} else if addr, ok := strings.CutPrefix(listenAddress, "tcp4/"); ok {
		listenAddress, listenNetwork = addr, "tcp4"
	} else {
		listenNetwork = "tcp"
	}

	if listenPath == "/" {
		//fmt.Printf("[!] Path is /, it means no password.\n")
		panic("[!] Path is /, it means no password.")
	}

	var ln net.Listener
	var errLn error
	if tlsCert != "" && tlsKey != "" {
		cert, err := tls.LoadX509KeyPair(tlsCert, tlsKey)
		if err != nil {
			panic(err)
		}

		tlsConfig := &tls.Config{
			Certificates: []tls.Certificate{cert},
			//MinVersion:                  tls.VersionTLS13,
			NextProtos:                  []string{"http/1.1"},
			DynamicRecordSizingDisabled: true,
		}

		ln, errLn = tls.Listen(listenNetwork, listenAddress, tlsConfig)
	} else {
		ln, errLn = net.Listen(listenNetwork, listenAddress)
		fmt.Printf("[!] TLS is not enabled, it is designed to be used behind TLS. Ignore this if you have already setup TLS reverse proxy.\n")
	}
	if errLn != nil {
		panic(errLn)
	}

	fmt.Printf("Listen:" + listenNetwork + listenAddress + listenPath + "\n")

	for {
		c, err := ln.Accept()
		if err != nil {
			continue
		}
		go handle(c)
	}
}

func handle(c net.Conn) {
	defer c.Close()

	// io.LimitedReader may fail silently
	lr := &io.LimitedReader{R: c, N: 32768}
	br := bufio.NewReader(lr)

	req, err := http.ReadRequest(br)
	if err != nil {
		//fmt.Printf(err.Error() + "\n")
		return
	}

	lr.N = (1 << 63) - 1

	if req.URL.Path != listenPath ||
		req.Header.Get("Upgrade") != "websocket" ||
		req.Header.Get("Connection") != "Upgrade" {
		c.Write(HTTP404)
		return
	}
	req = nil

	_, err = c.Write(HTTP101)
	if err != nil {
		return
	}

	//fmt.Printf("br:%d\n",br.Buffered())

	// ---VLESS Header Parse---
	header, err := br.Peek(22)
	if err != nil {
		return
	}
	// UUID
	for _, b := range header[1:17] {
		if b != 0 {
			return
		}
	}
	// Addon length
	if header[17] != 0 {
		return
	}
	// Command
	if header[18] != 1 {
		return
	}
	// Port
	port := strconv.Itoa(int(binary.BigEndian.Uint16(header[19:21])))
	// Address type
	atyp := header[21]
	br.Discard(22)
	var host string
	switch atyp {
	case 1: // IPv4
		tmp, err := br.Peek(4)
		if err != nil {
			return
		}
		host = net.IP(tmp[:]).String()
		br.Discard(4)

	case 2: // Domain
		domainLen, err := br.Peek(1)
		if err != nil {
			return
		}
		n := int(domainLen[0])
		br.Discard(1)
		tmp, err := br.Peek(n)
		if err != nil {
			return
		}
		host = string(tmp[:])
		br.Discard(n)

	case 3: // IPv6
		tmp, err := br.Peek(16)
		if err != nil {
			return
		}
		host = net.IP(tmp[:]).String()
		br.Discard(16)

	default:
		return
	}
	// ---VLESS Header Parse---

	target := net.JoinHostPort(host, port)
	fmt.Printf("connect:" + target + "\n")
	_dst, err := net.Dial("tcp", target)
	if err != nil {
		fmt.Println(err)
		return
	}
	dst := _dst.(*net.TCPConn) //de-virt
	defer dst.Close()

	//双向转发
	errCh := make(chan error, 2)

	go func() {
		//First Read
		//Safely drain bufio.Reader
		//fmt.Printf("br:%d\n", br.Buffered())
		var err error
		n := br.Buffered()
		if n > 0 {
			_, err = io.CopyN(dst, br, int64(n))
		}
		br = nil
		if err != nil {
			errCh <- err
			return
		}

		_, err = io.Copy(dst, c)
		errCh <- err
	}()

	go func() {
		//Pack VLESS Header and first packet together
		//Not packing HTTP 101 because Shadowrocket not support
		buf := make([]byte, 4096)
		//VLESS Header is 0,0 , start from 2
		var errW error
		// Notice n=0 and err!=nil
		n, err := dst.Read(buf[2:])
		if n > 0 {
			_, errW = c.Write(buf[:n+2])
		}
		buf = nil
		if errW != nil {
			errCh <- errW
			return
		}

		if err != nil {
			errCh <- err
			return
		}

		_, err = io.Copy(c, dst)
		errCh <- err
	}()

	err = <-errCh
	if err != nil {
		fmt.Printf("vless:" + err.Error() + "\n")
	}
}
