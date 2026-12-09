package cmd

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"

	"github.com/Cardamien/max9cli/broker"
	"github.com/Cardamien/max9cli/transport"
	"github.com/spf13/cobra"
)

var brokerCmd = &cobra.Command{
	Use:   "broker",
	Short: "Manage the max9cli broker daemon",
}

var brokerStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the running broker",
	RunE: func(cmd *cobra.Command, args []string) error {
		pidFile, err := brokerPIDFile()
		if err != nil {
			return err
		}
		pid := broker.ReadPID(pidFile)
		if pid == 0 {
			return fmt.Errorf("no broker running (no PID file)")
		}
		// A PID file left by a crashed broker may name a process that reused the PID: signal only
		// while a broker answers on its socket.
		if c, err := net.DialTimeout("unix", transport.BrokerSocketPath(), time.Second); err != nil {
			broker.RemovePIDFile(pidFile)
			return fmt.Errorf("no broker answers on %s (removed the PID file of process %d, not signalled)", transport.BrokerSocketPath(), pid)
		} else {
			c.Close()
		}
		if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
			broker.CleanStalePID(pidFile)
			return fmt.Errorf("broker process not found (cleaned stale PID)")
		}
		fmt.Fprintf(os.Stderr, "sent SIGTERM to broker (PID %d)\n", pid)
		return nil
	},
}

var brokerStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show broker status",
	RunE: func(cmd *cobra.Command, args []string) error {
		pidFile, err := brokerPIDFile()
		if err != nil {
			return err
		}

		pid := broker.ReadPID(pidFile)

		if pid == 0 || broker.IsStalePID(pidFile) {
			fmt.Println("broker: not running")
			return nil
		}

		status := map[string]any{
			"broker_pid": pid,
			"socket":     transport.BrokerSocketPath(),
			"running":    true,
		}

		if transport.DiscoverBroker() != "" {
			status["reachable"] = true
		}

		data, _ := json.MarshalIndent(status, "", "  ")
		fmt.Println(string(data))
		return nil
	},
}

func init() {
	brokerCmd.AddCommand(brokerStopCmd, brokerStatusCmd)
	rootCmd.AddCommand(brokerCmd)
}
