package core

import (
	"context"
	"errors"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/grandcat/zeroconf"
)

// Credentials are keyed by device ID; DNS-SD addresses are replaceable hints.
func (a *App) RequestDiscovery() error {
	a.mu.RLock()
	enabled, wake := a.discoveryEnabled, a.discoveryWake
	a.mu.RUnlock()
	if !enabled {
		return errors.New("局域网自动发现已关闭")
	}
	select {
	case wake <- struct{}{}:
	default:
	}
	return nil
}
func (a *App) setDiscoveryError(err error) {
	detail := ""
	if err != nil {
		detail = "局域网发现暂不可用，请检查本地网络权限与网络连接；正在自动重试"
		a.log.Printf("discovery: %v", err)
	}
	a.mu.Lock()
	if detail != a.discoveryError {
		a.discoveryError = detail
		a.revision++
	}
	a.mu.Unlock()
}

func discoveryNetwork() ([]net.Interface, string) {
	interfaces, _ := net.Interfaces()
	usable := []net.Interface{}
	signature := []string{}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagMulticast == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		found := false
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil || (!ipnet.IP.IsPrivate() && !ipnet.IP.IsLinkLocalUnicast()) {
				continue
			}
			signature = append(signature, iface.Name+":"+addr.String())
			found = true
		}
		if found {
			usable = append(usable, iface)
		}
	}
	sort.Strings(signature)
	return usable, strings.Join(signature, ";")
}

func (a *App) startDiscovery(port int) {
	a.mu.Lock()
	a.discoveryEnabled = true
	a.discoveryWake = make(chan struct{}, 1)
	a.mu.Unlock()
	a.startTask(func() {
		var service *zeroconf.Server
		var advertised string
		defer func() {
			if service != nil {
				service.Shutdown()
			}
		}()
		slots := make(chan struct{}, 8)
		for a.ctx.Err() == nil {
			ifaces, network := discoveryNetwork()
			name := a.DeviceName()
			key := network + "|" + name
			if service != nil && key != advertised {
				service.Shutdown()
				service = nil
			}
			var err error
			if len(ifaces) == 0 {
				err = errors.New("没有可用的局域网接口")
			} else if service == nil {
				// A stable unique host avoids collisions between accounts with the same hostname.
				ips := []string{}
				for _, iface := range ifaces {
					addrs, _ := iface.Addrs()
					for _, addr := range addrs {
						if ipnet, ok := addr.(*net.IPNet); ok && ipnet.IP.To4() != nil && (ipnet.IP.IsPrivate() || ipnet.IP.IsLinkLocalUnicast()) {
							ips = append(ips, ipnet.IP.String())
						}
					}
				}
				service, err = zeroconf.RegisterProxy("LocalFly-"+a.ID, "_localfly._tcp", "local.", port, "localfly-"+a.ID, ips, []string{"v=1", "id=" + a.ID, "name=" + name}, ifaces)
				if err == nil {
					advertised = key
				}
			}
			ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
			entries := make(chan *zeroconf.ServiceEntry, 32)
			if err == nil {
				var resolver *zeroconf.Resolver
				resolver, err = zeroconf.NewResolver(zeroconf.SelectIfaces(ifaces), zeroconf.SelectIPTraffic(zeroconf.IPv4))
				if err == nil {
					err = resolver.Browse(ctx, "_localfly._tcp", "local.", entries)
				}
			}
			a.setDiscoveryError(err)
			check := time.NewTicker(2 * time.Second)
			seen := map[string]bool{}
		round:
			for {
				select {
				case <-ctx.Done():
					break round
				case <-a.discoveryWake:
					break round
				case <-check.C:
					_, current := discoveryNetwork()
					if current != network || a.DeviceName() != name {
						break round
					}
					if err != nil {
						break round
					}
				case entry, ok := <-entries:
					if !ok {
						break round
					}
					if entry == nil {
						continue
					}
					txt := map[string]string{}
					for _, record := range entry.Text {
						if pair := strings.SplitN(record, "=", 2); len(pair) == 2 {
							txt[pair[0]] = pair[1]
						}
					}
					id := txt["id"]
					if txt["v"] != "1" || !validID(id) || id == a.ID || seen[id] {
						continue
					}
					seen[id] = true
					// Copy the entry: zeroconf owns the source buffers.
					addresses := []string{}
					for _, ip := range entry.AddrIPv4 {
						address := net.JoinHostPort(ip.String(), strconv.Itoa(entry.Port))
						if allowedAddress(address) == nil {
							addresses = append(addresses, address)
						}
					}
					select {
					case slots <- struct{}{}:
					default:
						delete(seen, id)
						continue
					}
					if !a.startTask(func() { defer func() { <-slots }(); a.discoverDevice(id, addresses) }) {
						<-slots
					}
				}
			}
			check.Stop()
			cancel()
			if a.ctx.Err() != nil {
				return
			}
			// Avoid spinning if a resolver fails immediately or refresh is clicked repeatedly.
			timer := time.NewTimer(300 * time.Millisecond)
			select {
			case <-a.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	})
}

func (a *App) discoverDevice(id string, addresses []string) bool {
	for _, address := range addresses {
		if a.ctx.Err() != nil {
			return false
		}
		if _, err := a.probeDevice(address, id); err == nil {
			return true
		}
	}
	return false
}
