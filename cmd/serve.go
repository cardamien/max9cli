package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Cardamien/max9cli/broker"
	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the max9cli broker daemon",
	Long:  "Starts a persistent broker that manages the Max socket connection and coordinates multi-agent access.",
	RunE: func(cmd *cobra.Command, args []string) error {
		pidFile, err := brokerPIDFile()
		if err != nil {
			return err
		}
		// Catch signals before anything is created: a SIGTERM during the 5 s Max dial left the socket
		// and the PID file behind.
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		defer signal.Stop(sig)

		// Check for existing broker
		if !broker.IsStalePID(pidFile) && broker.ReadPID(pidFile) > 0 {
			return fmt.Errorf("broker already running (PID %d). Use 'max9cli broker stop' to stop it", broker.ReadPID(pidFile))
		}
		broker.CleanStalePID(pidFile)

		socketPath := transport.ResolveSocketPath(flagSocket)
		listenPath := transport.BrokerSocketPath()

		b := broker.New(socketPath, listenPath)
		if err := b.Listen(); err != nil {
			return fmt.Errorf("broker listen: %w", err)
		}

		if err := broker.WritePIDFile(pidFile); err != nil {
			b.Stop()
			return fmt.Errorf("write PID: %w", err)
		}

		// Connect to Max
		if err := b.ConnectToMax(); err != nil {
			fmt.Fprintf(os.Stderr, "warning: Max not available (%v); requests fail until the broker is restarted with the agent running\n", err)
		}

		fmt.Fprintf(os.Stderr, "max9cli broker listening on %s\n", listenPath)

		// Wait for signal
		<-sig

		fmt.Fprintln(os.Stderr, "broker shutting down...")
		b.Stop()
		broker.RemovePIDFile(pidFile)
		return nil
	},
}

// brokerPIDFile is ~/.max9cli/broker.pid. Without a home folder it is an error: the path used to
// become the relative .max9cli/broker.pid in whatever folder the command ran in.
func brokerPIDFile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", fmt.Errorf("cannot find the home folder for the broker PID file: %v", err)
	}
	return filepath.Join(home, ".max9cli", "broker.pid"), nil
}

func init() {
	rootCmd.AddCommand(serveCmd)
}
