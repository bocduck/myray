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
	"uuid"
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

	//HTTP 101
	_, err = c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n"))
	if err != nil {
		return
	}

	host, port, err := vlessReadRequest(br)
	if err != nil {
		fmt.Println(err)
		return
	}

	target := net.JoinHostPort(host, port)
	fmt.Println("connect", target)
	dst, err := net.Dial("tcp", target)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer dst.Close()

	//VLESS response: Version + AddonLen + Addon
	//	_, err = c.Write([]byte{0, 0})
	//	if err != nil {
	//		fmt.Println(err)
	//	}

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
		//Not packing  HTTPUpgrade cause Shadowrocket not support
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

func vlessReadRequest(c *bufio.Reader) (string, string, error) {
	// Version
	var version [1]byte
	if _, err := io.ReadFull(c, version[:]); err != nil {
		return "", "", err
	}

	// UUID
	var uid [16]byte
	if _, err := io.ReadFull(c, uid[:]); err != nil {
		return "", "", err
	}
	if uid != [16]byte{} {
		return "", "", fmt.Errorf("uuid: all zero expect but %s", uuid.UUID(uid).String())
	}

	// Addon length
	var addonLen [1]byte
	if _, err := io.ReadFull(c, addonLen[:]); err != nil {
		return "", "", err
	}

	// Addon
	if _, err := io.CopyN(io.Discard, c, int64(addonLen[0])); err != nil {
		return "", "", err
	}

	// Command
	var cmd [1]byte
	if _, err := io.ReadFull(c, cmd[:]); err != nil {
		return "", "", err
	}

	// 1 = TCP, 2 = UDP, 3 = Mux
	if cmd[0] != 1 {
		return "", "", fmt.Errorf("unsupported command: %d", cmd[0])
	}

	// Port
	var portBuf [2]byte
	if _, err := io.ReadFull(c, portBuf[:]); err != nil {
		return "", "", err
	}
	//port := binary.BigEndian.Uint16(portBuf[:])
	port := strconv.Itoa(int(binary.BigEndian.Uint16(portBuf[:])))

	// Address type
	var atyp [1]byte
	if _, err := io.ReadFull(c, atyp[:]); err != nil {
		return "", "", err
	}

	var host string

	switch atyp[0] {
	case 1: // IPv4
		var ip [4]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return "", "", err
		}
		host = net.IP(ip[:]).String()

	case 2: // Domain
		var n [1]byte
		if _, err := io.ReadFull(c, n[:]); err != nil {
			return "", "", err
		}

		name := make([]byte, n[0])
		if _, err := io.ReadFull(c, name); err != nil {
			return "", "", err
		}
		host = string(name)

	case 3: // IPv6
		var ip [16]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return "", "", err
		}
		host = net.IP(ip[:]).String()

	default:
		return "", "", fmt.Errorf("unsupported address type: %d", atyp[0])
	}

	return host, port, nil
}
