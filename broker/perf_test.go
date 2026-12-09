package broker

import (
	"net"
	"path/filepath"
	"testing"
)

// BenchmarkHandleAgentShortLived measures the memory one short agent connection costs the broker: connect,
// send one blank line, close. The scanner buffer used to be allocated at 4 MiB up front.
func BenchmarkHandleAgentShortLived(b *testing.B) {
	br := New(filepath.Join(b.TempDir(), "unused.sock"), "")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		srv, cli := net.Pipe()
		done := make(chan struct{})
		go func() { br.handleAgent(srv); close(done) }()
		cli.Write([]byte("\n"))
		cli.Close()
		<-done
	}
}
