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
	"time"
)

var listenPath string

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
	fmt.Println("listen", listenNetwork, listenAddress)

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
		response := make([]byte, 0, 82)
		response = append(response, "HTTP/1.1 404 Not Found\r\nDate: "...)
		response = time.Now().UTC().AppendFormat(response, http.TimeFormat)
		response = append(response, "\r\nContent-Length: 0\r\n\r\n"...)
		_, _ = c.Write(response)
		return
	}

	_, err = c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n"))
	if err != nil {
		return
	}

	//---VLESS Header Parse---
	// Version
	var version [1]byte
	if _, err := io.ReadFull(c, version[:]); err != nil {
		return
	}
	// UUID
	var uid [16]byte
	if _, err := io.ReadFull(c, uid[:]); err != nil {
		return
	}
	if uid != [16]byte{} {
		return
	}
	// Addon length
	var addonLen [1]byte
	if _, err := io.ReadFull(c, addonLen[:]); err != nil {
		return
	}
	if addonLen[0] != 0 {
		return
	}
	// Command
	var cmd [1]byte
	if _, err := io.ReadFull(c, cmd[:]); err != nil {
		return
	}
	if cmd[0] != 1 {
		return
	}
	// Port
	var portBuf [2]byte
	if _, err := io.ReadFull(c, portBuf[:]); err != nil {
		return
	}
	port := strconv.Itoa(int(binary.BigEndian.Uint16(portBuf[:])))
	// Address type
	var atyp [1]byte
	if _, err := io.ReadFull(c, atyp[:]); err != nil {
		return
	}
	var host string
	switch atyp[0] {
	case 1: // IPv4
		var ip [4]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()

	case 2: // Domain
		var n [1]byte
		if _, err := io.ReadFull(c, n[:]); err != nil {
			return
		}

		name := make([]byte, n[0])
		if _, err := io.ReadFull(c, name); err != nil {
			return
		}
		host = string(name)

	case 3: // IPv6
		var ip [16]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()

	default:
		return
	}
	//---VLESS Header Parse---

	target := net.JoinHostPort(host, port)
	fmt.Println("connect", target)
	dst, err := net.Dial("tcp", target)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer dst.Close()

	//双向转发
	errCh := make(chan error, 2)

	go func() {
		//First Read
		//Safely drain bufio.Reader
		_, err := io.CopyN(dst, br, int64(br.Buffered()))
		br = nil
		if err != nil {
			errCh <- err
			return
		}

		_, err = io.Copy(dst, c)
		errCh <- err
	}()

	go func() {
		//Pack first few streams together
		//Not packing HTTP 101 together because Shadowrocket not support
		buf := make([]byte, 4096)
		//VLESS Header is 0,0 , start from 2
		n, err := dst.Read(buf[2:])
		if n > 0 {
			_, errW := c.Write(buf[:n+2])
			if errW != nil {
				errCh <- errW
				return
			}
		}
		buf = nil

		if err != nil {
			errCh <- err
			return
		}

		_, err = io.Copy(c, dst)
		errCh <- err
	}()

	err = <-errCh
	if err != nil {
		fmt.Println("vless:", err)
	}
}
