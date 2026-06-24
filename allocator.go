package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Range is an inclusive window of local ports.
type Range struct {
	Start int
	End   int
}

// ParseRange turns "9000-9100" into a validated Range.
func ParseRange(spec string) (Range, error) {
	parts := strings.Split(strings.TrimSpace(spec), "-")
	if len(parts) != 2 {
		return Range{}, fmt.Errorf("range %q must look like start-end", spec)
	}
	start, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return Range{}, fmt.Errorf("bad start port %q", parts[0])
	}
	end, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return Range{}, fmt.Errorf("bad end port %q", parts[1])
	}
	if start < 1 || end > 65535 {
		return Range{}, fmt.Errorf("ports must sit in 1-65535, got %d-%d", start, end)
	}
	if start > end {
		return Range{}, fmt.Errorf("start %d is above end %d", start, end)
	}
	return Range{Start: start, End: end}, nil
}

// Contains reports whether port belongs to the window.
func (r Range) Contains(port int) bool {
	return port >= r.Start && port <= r.End
}

// Size is the number of ports the window covers.
func (r Range) Size() int {
	return r.End - r.Start + 1
}

// Reservation is one leased port, stored as a single JSON line.
type Reservation struct {
	Port      int       `json:"port"`
	Owner     string    `json:"owner"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Expired reports whether the lease ran out at now.
func (r Reservation) Expired(now time.Time) bool {
	return !r.ExpiresAt.After(now)
}

// Allocator owns the reservations for one range and one store file.
type Allocator struct {
	rng   Range
	path  string
	held  map[int]Reservation
	nowFn func() time.Time
}

// LoadAllocator reads the JSONL store, tolerating a missing file.
func LoadAllocator(path string, rng Range) (*Allocator, error) {
	a := &Allocator{
		rng:   rng,
		path:  path,
		held:  make(map[int]Reservation),
		nowFn: time.Now,
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		var res Reservation
		if err := json.Unmarshal([]byte(text), &res); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", filepath.Base(path), line, err)
		}
		if !rng.Contains(res.Port) {
			continue
		}
		a.held[res.Port] = res
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return a, nil
}

// purge drops leases that already expired.
func (a *Allocator) purge(now time.Time) {
	for port, res := range a.held {
		if res.Expired(now) {
			delete(a.held, port)
		}
	}
}

// Reserve hands out the lowest free port and records the lease.
func (a *Allocator) Reserve(owner string, lease time.Duration, now time.Time) (int, error) {
	if lease <= 0 {
		return 0, errors.New("lease must be positive")
	}
	a.purge(now)
	for port := a.rng.Start; port <= a.rng.End; port++ {
		if _, taken := a.held[port]; taken {
			continue
		}
		a.held[port] = Reservation{Port: port, Owner: owner, ExpiresAt: now.Add(lease)}
		return port, nil
	}
	return 0, fmt.Errorf("no free port left in %d-%d", a.rng.Start, a.rng.End)
}

// Release removes a reservation, failing when the port is unknown.
func (a *Allocator) Release(port int) error {
	if _, ok := a.held[port]; !ok {
		return fmt.Errorf("port %d is not reserved", port)
	}
	delete(a.held, port)
	return nil
}

// List returns live reservations sorted by port.
func (a *Allocator) List(now time.Time) []Reservation {
	a.purge(now)
	return a.sorted()
}

func (a *Allocator) sorted() []Reservation {
	out := make([]Reservation, 0, len(a.held))
	for _, res := range a.held {
		out = append(out, res)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

// Save rewrites the store through a temp file so a crash cannot truncate it.
func (a *Allocator) Save() error {
	if dir := filepath.Dir(a.path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := a.path + ".tmp"
	file, err := os.Create(tmp)
	if err != nil {
		return err
	}
	writer := bufio.NewWriter(file)
	for _, res := range a.sorted() {
		payload, err := json.Marshal(res)
		if err != nil {
			file.Close()
			return err
		}
		if _, err := writer.Write(append(payload, '\n')); err != nil {
			file.Close()
			return err
		}
	}
	if err := writer.Flush(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, a.path)
}
