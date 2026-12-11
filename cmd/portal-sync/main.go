package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/SamuelCheston/SamuelPortal-References/internal/refsync"
)

func main() {
	root := flag.String("root", ".", "root containing content/config and content/references")
	only := flag.String("only", "", "comma-separated project names")
	publish := flag.String("publish", "", "sync and atomically publish a content-addressed pack here")
	force := flag.Bool("force", false, "refresh fresh generated shards")
	pack := flag.String("pack", "", "write a versioned reference pack to this directory")
	example := flag.Bool("canonical-only", false, "pack source-controlled documents without generated English/Chinese snapshots")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *pack != "" {
		if *publish != "" {
			log.Fatal("-pack and -publish are different operations")
		}
		manifest, err := refsync.Pack(*root, *pack, *example)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("packed reference version %s (%d files)\n", manifest.ContentVersion, len(manifest.Files))
		return
	}
	var projectList []string
	for _, name := range strings.Split(*only, ",") {
		if name = strings.TrimSpace(name); name != "" {
			projectList = append(projectList, name)
		}
	}
	age, err := strconv.ParseFloat(os.Getenv("REFERENCE_SYNC_MAX_AGE_HOURS"), 64)
	if err != nil || age <= 0 || age > 1e6 {
		age = 24
	}
	summary, err := refsync.Sync(ctx, refsync.Options{
		Root: *root, Only: projectList, Force: *force || os.Getenv("REFERENCE_SYNC_FORCE") == "1",
		Token: strings.TrimSpace(os.Getenv("GITHUB_TOKEN")), MaxAge: time.Duration(age * float64(time.Hour)),
	}, os.Stdout)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("reference sync done: %d ok, %d missing, %d failed, %d pending\n", summary.OK, summary.Missing, summary.Failed, summary.Pending)
	_, latestErr := os.Lstat(filepath.Join(*publish, "latest"))
	if *publish != "" && (summary.Updated > 0 || summary.Failed == 0 && os.IsNotExist(latestErr)) {
		manifest, err := refsync.PublishPack(*root, *publish)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("published reference version %s (%d files)\n", manifest.ContentVersion, len(manifest.Files))
	}
	if summary.Failed > 0 {
		os.Exit(1)
	}
}
