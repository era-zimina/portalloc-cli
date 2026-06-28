package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "portalloc:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("portalloc", flag.ContinueOnError)
	rangeSpec := fs.String("range", "9000-9100", "inclusive port range, start-end")
	lease := fs.Duration("lease", 60*time.Second, "how long a reservation stays valid")
	store := fs.String("store", "ports.jsonl", "reservation store file")
	owner := fs.String("owner", "", "label recorded with the reservation")
	releasePort := fs.Int("release", 0, "release this port and exit")
	list := fs.Bool("list", false, "print active reservations")
	if err := fs.Parse(args); err != nil {
		return err
	}

	rng, err := ParseRange(*rangeSpec)
	if err != nil {
		return err
	}
	alloc, err := LoadAllocator(*store, rng)
	if err != nil {
		return err
	}

	now := time.Now()
	if *list {
		for _, res := range alloc.List(now) {
			fmt.Printf("%d\t%s\t%s\n", res.Port, res.Owner, res.ExpiresAt.Format(time.RFC3339))
		}
		return nil
	}
	if *releasePort != 0 {
		if err := alloc.Release(*releasePort); err != nil {
			return err
		}
		if err := alloc.Save(); err != nil {
			return err
		}
		fmt.Printf("released %d\n", *releasePort)
		return nil
	}

	port, err := alloc.Reserve(*owner, *lease, now)
	if err != nil {
		return err
	}
	if err := alloc.Save(); err != nil {
		return err
	}
	fmt.Println(port)
	return nil
}
