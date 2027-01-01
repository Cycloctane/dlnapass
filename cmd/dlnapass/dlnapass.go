package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Cycloctane/dlnapass/internal/upnp"
)

const defaultMaxAgeSec = 1800

var version = "dev"

var (
	showVersion = flag.Bool("version", false, "Print version and exit")
	locationStr = flag.String("u", "", "URL of upnp device's root description xml")
	nicStr      = flag.String("i", "", "Network interface for multicast")
	proxyAddr   = flag.String("p", "", "Listen address (e.g. :8201) of a http proxy to the device, for clients that cannot reach it directly")
	maxAge      = flag.Int("t", defaultMaxAgeSec, "Max age of upnp notify in seconds")
	verbose     = flag.Bool("verbose", false, "Verbose logging (enable go-ssdp logger)")
)

func main() {
	flag.Parse()
	logger := log.New(os.Stdout, "", 0)
	if *showVersion {
		logger.Printf("dlnapass %s\n", version)
		return
	}
	if *maxAge < defaultMaxAgeSec {
		logger.Fatalln("Error: Max-age should be greater than 1800 seconds.")
	}
	location, err := url.Parse(*locationStr)
	if err != nil || !location.IsAbs() {
		logger.Fatalln("Error: Invalid root description URL.")
	}

	if *nicStr != "" {
		nic, err := net.InterfaceByName(*nicStr)
		if err != nil {
			logger.Panicln(err)
		}
		upnp.SetInterface(nic)
	}

	desc, err := upnp.GetDesc(location.String())
	if err != nil {
		logger.Fatalf("Cannot get root description with provided URL: %s\n", err)
	}

	if *verbose {
		upnp.SetLogger(logger)
	}
	logger.Printf(
		"DeviceType: %s\nModelName: %s\nFriendlyName: %s\n\n",
		desc.Device.DeviceType, desc.Device.ModelName, desc.Device.FriendlyName,
	)
	logger.SetFlags(log.Ltime)
	logger.SetPrefix("[+] ")

	var advertised any = location.String()
	proxyErr := make(chan error, 1)
	if *proxyAddr != "" {
		if location.Scheme != "http" {
			logger.Fatalln("Error: Proxy only supports http root description URL.")
		}
		listener, err := net.Listen("tcp4", *proxyAddr)
		if err != nil {
			logger.Fatalf("Cannot start proxy: %s\n", err)
		}
		var accessLog *log.Logger
		if *verbose {
			accessLog = logger
		}
		go func() {
			proxyErr <- http.Serve(listener, upnp.NewProxy(location, logger, accessLog))
		}()
		advertised = upnp.ProxyLocation(location, listener.Addr().(*net.TCPAddr))
		logger.Printf("Proxying %s to %s\n", listener.Addr(), location.Host)
	}
	logger.Println("Starting SSDP advertisement...")

	ads, err := upnp.SetupAdvertise(advertised, desc, *maxAge)
	if err != nil {
		logger.Panicln(err)
	}

	repeat := time.Tick(time.Duration(*maxAge) * time.Second)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

loop:
	for {
		select {
		case <-quit:
			break loop
		case err := <-proxyErr:
			logger.Printf("Proxy stopped: %s\n", err)
			break loop
		case <-repeat:
			if !upnp.IsAlive(location.String(), desc.Device.UDN) {
				logger.Printf("Cannot reach original device at %s.\n", location)
				break loop
			} else if err := ads.NotifyAll(); err != nil {
				logger.Println(err)
				break loop
			}
		}
	}

	logger.Println("Closing SSDP advertisement. Sending ssdp:byebye...")
	ads.CloseAll()
}
