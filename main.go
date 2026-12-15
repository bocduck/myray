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
		return
	}
	req = nil

	_, err = c.Write(HTTP101)
	if err != nil {
		return
	}

	//fmt.Printf("br:%d\n",br.Buffered())

	// ---VLESS Header Parse---
	// io.ReadFull临时buffer，会逃逸到堆
	// 暂不加复杂处理，简易节省内存
	// 读到地址部分后，从0开始复写
	header := make([]byte, 255)
	if _, err := io.ReadFull(br, header[:22]); err != nil {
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
	// Address type : header[21]
	var host string
	switch header[21] {
	// 地址从0开始复写
	case 1: // IPv4
		if _, err := io.ReadFull(br, header[:4]); err != nil {
			return
		}
		host = net.IP(header[:4]).String()

	case 2: // Domain
		if _, err := io.ReadFull(br, header[:1]); err != nil {
			return
		}
		domainLen := header[0]
		if _, err := io.ReadFull(br, header[:domainLen]); err != nil {
			return
		}
		host = string(header[:domainLen])

	case 3: // IPv6
		if _, err := io.ReadFull(br, header[:16]); err != nil {
			return
		}
		host = net.IP(header[:16]).String()

	default:
		return
	}
	header = nil
	// ---VLESS Header Parse---

	target := net.JoinHostPort(host, port)
	fmt.Printf("connect:" + target + "\n")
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
		//fmt.Printf("br:%d\n", br.Buffered())
		n := br.Buffered()
		if n > 0 {
			_, errBr := io.CopyN(dst, br, int64(br.Buffered()))
			if errBr != nil {
				errCh <- errBr
				return
			}
		}
		br = nil

		_, err := io.Copy(dst, c)
		errCh <- err
	}()

	go func() {
		//Pack VLESS Header and first packet together
		//Not packing HTTP 101 because Shadowrocket not support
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
		fmt.Printf("vless:" + err.Error() + "\n")
	}
}
