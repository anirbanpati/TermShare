// TermShare – Instant, encrypted P2P terminal sharing for Linux.
//
// Usage:
//
//	termshare host [--readonly] [--record FILE] [--tunnel PORT] [--server URL]
//	termshare join  CODE        [--tunnel-local PORT] [--server URL]
//	termshare server            # run a local signaling server
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	tswebrtc "github.com/termshare/termshare/internal/webrtc"
)

const banner = `
  ████████╗███████╗██████╗ ███╗   ███╗███████╗██╗  ██╗ █████╗ ██████╗ ███████╗
  ╚══██╔══╝██╔════╝██╔══██╗████╗ ████║██╔════╝██║  ██║██╔══██╗██╔══██╗██╔════╝
     ██║   █████╗  ██████╔╝██╔████╔██║███████╗███████║███████║██████╔╝█████╗  
     ██║   ██╔══╝  ██╔══██╗██║╚██╔╝██║╚════██║██╔══██║██╔══██║██╔══██╗██╔══╝  
     ██║   ███████╗██║  ██║██║ ╚═╝ ██║███████║██║  ██║██║  ██║██║  ██║███████╗
     ╚═╝   ╚══════╝╚═╝  ╚═╝╚═╝     ╚═╝╚══════╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝
                       Instant Encrypted P2P Terminal Sharing
`

func main() {
	root := &cobra.Command{
		Use:   "termshare",
		Short: "Instant encrypted P2P terminal sharing",
		Long:  banner + "\nShare your terminal with anyone via a 6-digit code. No port forwarding required.",
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			if cmd.Name() == "termshare" {
				fmt.Println(banner)
			}
		},
	}

	// ── host command ──────────────────────────────────────────────────────────
	var (
		hostReadOnly   bool
		hostRecord     bool
		hostRecordPath string
		hostTunnelPort int
		hostServer     string
	)

	hostCmd := &cobra.Command{
		Use:   "host",
		Short: "Start a new terminal sharing session (you are the host)",
		Example: `  termshare host
  termshare host --readonly
  termshare host --record session.cast
  termshare host --tunnel 3000`,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println(banner)

			if hostRecord && hostRecordPath == "" {
				hostRecordPath = fmt.Sprintf("termshare_%s.cast",
					time.Now().Format("20060102_150405"))
			}

			return tswebrtc.RunHost(tswebrtc.HostOptions{
				ServerURL:  hostServer,
				ReadOnly:   hostReadOnly,
				Record:     hostRecord,
				RecordPath: hostRecordPath,
				TunnelPort: hostTunnelPort,
			})
		},
	}
	hostCmd.Flags().BoolVar(&hostReadOnly, "readonly", false, "View-only mode: guests cannot type commands")
	hostCmd.Flags().BoolVar(&hostRecord, "record", false, "Record the session to an asciinema-compatible .cast file")
	hostCmd.Flags().StringVar(&hostRecordPath, "record-path", "", "Path for the recording file (default: termshare_TIMESTAMP.cast)")
	hostCmd.Flags().IntVar(&hostTunnelPort, "tunnel", 0, "Expose a local port to the guest (e.g. --tunnel 3000)")
	hostCmd.Flags().StringVar(&hostServer, "server", "", "Signaling server URL (default: ws://localhost:8765/ws)")

	// ── join command ──────────────────────────────────────────────────────────
	var (
		guestTunnelPort int
		guestServer     string
	)

	joinCmd := &cobra.Command{
		Use:   "join CODE",
		Short: "Join an existing session as a guest",
		Args:  cobra.ExactArgs(1),
		Example: `  termshare join 123456
  termshare join 123456 --tunnel-local 3000`,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println(banner)
			code := args[0]
			if len(code) != 6 {
				return fmt.Errorf("invalid code %q: must be exactly 6 digits", code)
			}
			return tswebrtc.RunGuest(tswebrtc.GuestOptions{
				ServerURL:  guestServer,
				Code:       code,
				TunnelPort: guestTunnelPort,
			})
		},
	}
	joinCmd.Flags().IntVar(&guestTunnelPort, "tunnel-local", 0, "Local port to listen on for the host's tunnel (e.g. --tunnel-local 3000)")
	joinCmd.Flags().StringVar(&guestServer, "server", "", "Signaling server URL (default: ws://localhost:8765/ws)")

	// ── version command ───────────────────────────────────────────────────────
	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "Print TermShare version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println("TermShare v1.0.0-alpha")
			fmt.Println("Built with Go + Pion WebRTC")
		},
	}

	root.AddCommand(hostCmd, joinCmd, versionCmd)

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
