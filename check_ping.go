package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

func doPing(packets int, host string, timeout int) (string, error) {
	cmd := exec.Command(
		"ping",
		"-q",
		"-W",
		strconv.Itoa(timeout),
		"-c",
		strconv.Itoa(packets),
		host,
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func getPacketLoss(output string) (float64, error) {
	var outputSliced []string

	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "packet loss") {
			outputSliced = append(outputSliced, line)
		}
	}

	if len(outputSliced) == 0 {
		// If no packet loss information is found, return 100% packet loss and an error
		return 100, fmt.Errorf("no packet loss information found in ping output")
	}

	re := regexp.MustCompile(`(\d+(?:\.\d+)?)%`)

	matches := re.FindStringSubmatch(outputSliced[0])
	var packetLoss string
	if len(matches) > 1 {
		packetLoss = matches[1]
	}

	packetLossFloat, err := strconv.ParseFloat(packetLoss, 64)
	if err != nil {
		// If parsing fails, return 100% packet loss and the error
		return 100, err
	}

	return packetLossFloat, nil
}

func getRTT(output string) (float64, error) {
	var outputSliced []string

	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "rtt") && strings.Contains(line, "avg") {
			outputSliced = append(outputSliced, line)
		}
	}

	if len(outputSliced) == 0 {
		return 0, fmt.Errorf("no RTT information found in ping output")
	}

	re := regexp.MustCompile(`= ([\d\.]+)/([\d\.]+)/([\d\.]+)/([\d\.]+) ms`)

	matches := re.FindStringSubmatch(outputSliced[0])
	var rtt string
	if len(matches) > 2 {
		rtt = matches[2]
	}

	rttFloat, err := strconv.ParseFloat(rtt, 64)
	if err != nil {
		return 0, err
	}

	return rttFloat, nil
}

func main() {

	var warnPacketLoss string
	var criticalPacketLoss string
	var timeout int
	var packets int
	var host string

	warnPacketLossHelp := "Comma-separated values for packet loss, transit time to trigger a warning"
	criticalPacketLossHelp := "Comma-separated values for packet loss, transit time to trigger a critical alert"
	timeoutHelp := "ping timeout in seconds"
	packetsHelp := "number of ping packets to send"
	hostHelp := "host to ping"

	flag.StringVar(&warnPacketLoss, "warn", "20,100", warnPacketLossHelp)
	flag.StringVar(&warnPacketLoss, "w", "20,100", warnPacketLossHelp)

	flag.StringVar(&criticalPacketLoss, "critical", "50,200", criticalPacketLossHelp)
	flag.StringVar(&criticalPacketLoss, "c", "50,200", criticalPacketLossHelp)

	flag.IntVar(&timeout, "timeout", 5, timeoutHelp)
	flag.IntVar(&timeout, "t", 5, timeoutHelp)

	flag.IntVar(&packets, "packets", 3, packetsHelp)
	flag.IntVar(&packets, "p", 3, packetsHelp)

	flag.StringVar(&host, "host", "google.com", hostHelp)
	flag.StringVar(&host, "H", "google.com", hostHelp)

	flag.Parse()

	if runtime.GOOS == "windows" {
		fmt.Println("UNKNOWN: This plugin does not support Windows")
		os.Exit(3)
	}

	if host == "" {
		fmt.Fprintln(os.Stderr, "Error: -H or --host is required")
		flag.Usage()
		os.Exit(1)
	}

	if packets == 0 {
		fmt.Fprintln(os.Stderr, "Error: -p or --packets is required")
		flag.Usage()
		os.Exit(1)
	}

	if timeout == 0 {
		fmt.Fprintln(os.Stderr, "Error: -t or --timeout is required")
		flag.Usage()
		os.Exit(1)
	}

	if criticalPacketLoss == "" {
		fmt.Fprintln(os.Stderr, "Error: -c or --critical is required")
		flag.Usage()
		os.Exit(1)
	}

	if warnPacketLoss == "" {
		fmt.Fprintln(os.Stderr, "Error: -w or --warn is required")
		flag.Usage()
		os.Exit(1)
	}

	warnParts := strings.Split(warnPacketLoss, ",")
	if len(warnParts) != 2 {
		fmt.Printf("UNKNOWN: invalid warning packet-loss threshold")
		os.Exit(3)
	}

	criticalParts := strings.Split(criticalPacketLoss, ",")
	if len(criticalParts) != 2 {
		fmt.Printf("UNKNOWN: invalid critical packet-loss threshold")
		os.Exit(3)
	}

	wpl, err := strconv.ParseFloat(warnParts[0], 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "UNKNOWN: invalid warning packet-loss threshold: %v\n", err)
		os.Exit(3)
	}

	cpl, err := strconv.ParseFloat(criticalParts[0], 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "UNKNOWN: invalid critical packet-loss threshold: %v\n", err)
		os.Exit(3)
	}

	wrtt, err := strconv.ParseFloat(warnParts[1], 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "UNKNOWN: invalid warning rtt threshold: %v\n", err)
		os.Exit(3)
	}

	crtt, err := strconv.ParseFloat(criticalParts[1], 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "UNKNOWN: invalid critical rtt threshold: %v\n", err)
		os.Exit(3)
	}

	ping, err := doPing(packets, host, timeout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "UNKNOWN: Error occurred while pinging host: %v\n", err)
		os.Exit(3)
	}

	pktloss, err := getPacketLoss(ping)
	if err != nil {
		fmt.Fprintf(os.Stderr, "UNKNOWN: Error occurred while parsing packet loss: %v\n", err)
		os.Exit(3)
	}

	rtt, err := getRTT(ping)
	if err != nil {
		fmt.Fprintf(os.Stderr, "UNKNOWN: Error occurred while parsing rtt: %v\n", err)
		os.Exit(3)
	}

	if pktloss >= cpl || rtt >= crtt {
		fmt.Printf("CRITICAL: packet loss %.2f%%, rtt avg %.2f ms\n", pktloss, rtt)
		os.Exit(2)
	}

	if pktloss >= wpl || rtt >= wrtt {
		fmt.Printf("WARNING: packet loss %.2f%%, rtt avg %.2f ms\n", pktloss, rtt)
		os.Exit(1)
	}

	fmt.Printf("OK: packet loss %.2f%%, rtt avg %.2f ms\n", pktloss, rtt)
	os.Exit(0)

}
