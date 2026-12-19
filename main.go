package main

import (
	"bufio"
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
var HTTP403 = []byte("HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n")

func main() {
	var listenNetwork string
	var listenAddress string
	flag.StringVar(&listenAddress, "s", "127.0.0.1:8080", "Listen address")
	flag.StringVar(&listenPath, "path", "/", "Listen path")
	flag.Parse()

	if strings.HasPrefix(listenAddress, "unix/") {
		listenAddress = strings.TrimPrefix(listenAddress, "unix/")
		listenNetwork = "unix"
	} else {
		listenNetwork = "tcp"
	}

	ln, err := net.Listen(listenNetwork, listenAddress)
	if err != nil {
		panic(err)
	}
	fmt.Printf("listen:" + listenNetwork + listenAddress + listenPath + "\n")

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

	br := bufio.NewReader(c)

	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	if req.URL.Path != listenPath ||
		req.Header.Get("Upgrade") != "websocket" ||
		req.Header.Get("Connection") != "Upgrade" {
		c.Write(HTTP403)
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
