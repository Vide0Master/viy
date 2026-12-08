package checks

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// probePing sends one ICMP echo and waits for it to come back.
func probePing(ctx context.Context, target string) error {
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, target)
	if err != nil {
		return err
	}
	to := ips[0]
	for _, a := range ips {
		if a.IP.To4() != nil { // IPv4 is there more often than IPv6
			to = a
			break
		}
	}
	networks, local, protocol := []string{"udp4", "ip4:icmp"}, "0.0.0.0", 1
	var ask, answer icmp.Type = ipv4.ICMPTypeEcho, ipv4.ICMPTypeEchoReply
	if to.IP.To4() == nil {
		networks, local, protocol = []string{"udp6", "ip6:ipv6-icmp"}, "::", 58
		ask, answer = ipv6.ICMPTypeEchoRequest, ipv6.ICMPTypeEchoReply
	}
	// The unprivileged kind first; the raw one needs root.
	var conn *icmp.PacketConn
	var address net.Addr = &net.UDPAddr{IP: to.IP, Zone: to.Zone}
	if conn, err = icmp.ListenPacket(networks[0], local); err != nil {
		address = &net.IPAddr{IP: to.IP, Zone: to.Zone}
		if conn, err = icmp.ListenPacket(networks[1], local); err != nil {
			return fmt.Errorf("ping is not allowed here, see the guide: %w", err)
		}
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	// Tells our answer from another's: the kernel may replace the identifier.
	mark := make([]byte, 16)
	if _, err := rand.Read(mark); err != nil {
		return err
	}
	packet, err := (&icmp.Message{Type: ask, Body: &icmp.Echo{ID: 1, Seq: 1, Data: mark}}).Marshal(nil)
	if err != nil {
		return err
	}
	if _, err := conn.WriteTo(packet, address); err != nil {
		return err
	}
	reply := make([]byte, 1500)
	for {
		n, _, err := conn.ReadFrom(reply)
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			return fmt.Errorf("no answer from %s", to.IP)
		}
		if err != nil {
			return err
		}
		m, err := icmp.ParseMessage(protocol, reply[:n])
		if err != nil || m.Type != answer {
			continue
		}
		if echo, ok := m.Body.(*icmp.Echo); ok && bytes.Equal(echo.Data, mark) {
			return nil
		}
	}
}
