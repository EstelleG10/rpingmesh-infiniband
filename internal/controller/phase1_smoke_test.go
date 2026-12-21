package controller

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/yuuki/rpingmesh/internal/controller/analyzer"
	pb "github.com/yuuki/rpingmesh/proto/controller_agent"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func TestPhase1ReportSmoke(t *testing.T) {
	svc := newTestService(&fakeRegistry{})
	svc.SetAnalyzer(analyzer.New(analyzer.Config{Cluster: analyzer.Thresholds{LossRatio: 0.02, NetworkRTTP99Ns: 500000}}, nil))
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	pb.RegisterControllerServiceServer(server, svc)
	defer server.Stop()
	go func() {
		if err := server.Serve(listener); err != nil && err != grpc.ErrServerStopped {
			t.Errorf("serve failed %v", err)
		}
	}()
	conn, err := grpc.NewClient("passthrough:///demo", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := pb.NewControllerServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	start := uint64(time.Now().Truncate(30 * time.Second).Add(-30 * time.Second).UnixNano())
	for _, tc := range []struct {
		agent, tor string
		failed     uint32
		p99        uint64
		want       uint32
	}{
		{"agent-a", "tor-a", 2, 500000, 0},
		{"agent-b", "tor-b", 8, 100000, 1},
		{"agent-c", "tor-c", 0, 750000, 1},
		{"agent-d", "tor-d", 8, 750000, 1},
	} {
		s := summaryFixture(tc.tor, "tor-x", 100, tc.failed)
		s.PinglistType = pb.PinglistType_INTER_TOR
		s.SourceGid = "fe80::" + tc.agent[len(tc.agent)-1:]
		s.WindowStartUnixNs = start
		s.WindowDurationMs = 30000
		s.NetworkRttP99Ns = tc.p99
		ack, err := client.ReportProbeAnalysis(ctx, &pb.ProbeAnalysisReport{AgentId: tc.agent, Summaries: []*pb.PathSummary{s}})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s -> tor-x loss=%d%% p99=%d ns accepted=%t flagged summaries=%d", tc.tor, tc.failed, tc.p99, ack.GetAccepted(), ack.GetSloViolations())
		if !ack.GetAccepted() || ack.GetSloViolations() != tc.want {
			t.Errorf("%s expected accepted report with %d flagged summaries", tc.agent, tc.want)
		}
	}
}
