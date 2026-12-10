// Command hw3-resources displays systemd resource counters for the named units.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type sample struct {
	at                           time.Time
	cpu, memory, ingress, egress uint64
}

func readSample(unit string) (sample, error) {
	const properties = "CPUUsageNSec,MemoryCurrent,IPIngressBytes,IPEgressBytes"
	cmd := exec.Command("systemctl", "show", "--property="+properties, "--", unit)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return sample{}, fmt.Errorf("read %s: %w", unit, err)
	}

	s := sample{at: time.Now()}
	fields := map[string]*uint64{
		"CPUUsageNSec": &s.cpu, "MemoryCurrent": &s.memory,
		"IPIngressBytes": &s.ingress, "IPEgressBytes": &s.egress,
	}
	for line := range strings.Lines(string(data)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		if dst, ok := fields[key]; ok {
			*dst, err = strconv.ParseUint(value, 10, 64)
			if err != nil {
				return sample{}, fmt.Errorf("%s: %s unavailable (%s); check service accounting", unit, key, value)
			}
			delete(fields, key)
		}
	}
	if len(fields) != 0 {
		return sample{}, fmt.Errorf("%s: missing systemd counters; check service accounting", unit)
	}
	return s, nil
}

func run(units []string) error {
	if len(units) == 0 {
		return fmt.Errorf("usage: hw3-resources UNIT [UNIT ...]")
	}
	previous := make([]sample, len(units))
	fmt.Printf("%-30s %6s %11s %12s %12s\n", "unit", "CPU %", "RAM MiB", "RX B/s", "TX B/s")
	for {
		for i, unit := range units {
			now, err := readSample(unit)
			if err != nil {
				return err
			}
			last := previous[i]
			previous[i] = now
			if last.at.IsZero() || now.cpu < last.cpu || now.ingress < last.ingress || now.egress < last.egress {
				continue
			}
			elapsed := now.at.Sub(last.at)
			fmt.Printf("%-30s %6.1f %11.1f %12.0f %12.0f\n", unit,
				100*float64(now.cpu-last.cpu)/float64(elapsed.Nanoseconds()), float64(now.memory)/(1<<20),
				float64(now.ingress-last.ingress)/elapsed.Seconds(), float64(now.egress-last.egress)/elapsed.Seconds())
		}
		time.Sleep(2 * time.Second)
	}
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
