package views

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"

	"github.com/alexnakagama/drydock/internal/docker/dockerfake"
	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

// ipamConfig returns an IPAM configuration with the given subnet and
// gateway; an empty string leaves that part unset.
func ipamConfig(subnet, gateway string) network.IPAMConfig {
	var c network.IPAMConfig
	if subnet != "" {
		c.Subnet = netip.MustParsePrefix(subnet)
	}
	if gateway != "" {
		c.Gateway = netip.MustParseAddr(gateway)
	}
	return c
}

func TestNetworkDetailBridge(t *testing.T) {
	f := dockerfake.New()
	id := addNetwork(t, f, network.Network{Name: "app_net", IPAM: network.IPAM{Config: []network.IPAMConfig{
		ipamConfig("172.17.0.0/16", "172.17.0.1"),
	}}})
	attached(t, f, 0, "web", container.StateRunning, "app_net")
	attached(t, f, 1, "db", container.StateExited, "app_net")
	e := networksEnv(t, f, 160, 30)
	e.selectNetwork("app_net")

	title, secs, ok := detailOf(t, e.networksView())
	if !ok || title != "app_net" {
		t.Fatalf("Detail = %q, %v; want app_net, true", title, ok)
	}
	if got, want := sectionTitles(secs), []string{"Network", "Attached"}; !slices.Equal(got, want) {
		t.Errorf("sections %q, want %q", got, want)
	}
	wantTexts(t, secs, "Network", "ID", store.ShortID(id))
	wantTexts(t, secs, "Network", "DRIVER", "bridge")
	wantTexts(t, secs, "Network", "SCOPE", "local")
	wantTexts(t, secs, "Network", "INTERNAL", "no")
	wantTexts(t, secs, "Network", "SUBNET", "172.17.0.0/16")
	wantTexts(t, secs, "Network", "GATEWAY", "172.17.0.1")
	wantTexts(t, secs, "Attached", "", "○ db", "● web")
	if got, want := detailTones(t, secs, "Attached", ""), []components.Tone{components.ToneDim, components.ToneGood}; !slices.Equal(got, want) {
		t.Errorf("Attached tones %v, want %v", got, want)
	}
}

func TestNetworkDetailTwoConfigs(t *testing.T) {
	f := dockerfake.New()
	addNetwork(t, f, network.Network{Name: "dual", Internal: true, IPAM: network.IPAM{Config: []network.IPAMConfig{
		ipamConfig("172.21.0.0/16", "172.21.0.1"),
		{}, // no subnet and no gateway: left out
		ipamConfig("fd00::/64", ""),
	}}})
	e := networksEnv(t, f, 160, 30)
	e.selectNetwork("dual")

	_, secs, _ := detailOf(t, e.networksView())
	wantTexts(t, secs, "Network", "INTERNAL", "yes")
	var got [][2]string
	for _, s := range secs {
		for _, fl := range s.Fields {
			if fl.Label != "SUBNET" && fl.Label != "GATEWAY" {
				continue
			}
			text := ""
			if len(fl.Values) > 0 {
				text = fl.Values[0].Text
			}
			got = append(got, [2]string{fl.Label, text})
		}
	}
	want := [][2]string{
		{"SUBNET", "172.21.0.0/16"}, {"GATEWAY", "172.21.0.1"},
		{"SUBNET", "fd00::/64"}, {"GATEWAY", ""}, // drawn as -
	}
	if !slices.Equal(got, want) {
		t.Errorf("IPAM fields %q, want %q", got, want)
	}
	wantTexts(t, secs, "Attached", "")
}

func TestNetworkDetailWithoutIPAM(t *testing.T) {
	f := dockerfake.New()
	e := networksEnv(t, f, 160, 30)
	e.selectNetwork(dockerfake.NoneNetwork)

	title, secs, ok := detailOf(t, e.networksView())
	if !ok || title != dockerfake.NoneNetwork {
		t.Fatalf("Detail = %q, %v; want none, true", title, ok)
	}
	wantTexts(t, secs, "Network", "SUBNET")
	for _, s := range secs {
		for _, fl := range s.Fields {
			if fl.Label == "GATEWAY" {
				t.Errorf("GATEWAY shown without IPAM data: %+v", fl)
			}
		}
	}
}
