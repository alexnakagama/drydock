package views

import (
	"cmp"
	"slices"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"

	"github.com/alexnakagama/drydock/internal/store"
	"github.com/alexnakagama/drydock/internal/ui"
	"github.com/alexnakagama/drydock/internal/ui/components"
)

var _ ui.Detailer = (*containersView)(nil)

// detailMeterWidth is the width, in cells, of the memory meter in the
// detail pane's Usage section.
const detailMeterWidth = 10

// Detail describes the selected container for the detail pane
// (ui.Detailer): its state, image, age and ports; its Compose project and
// service, when it has either label; the networks it is attached to with
// its address on each; its mounts; and, while the table shows stats, its
// CPU and MEM as the row shows them, with a memory meter when its limit is
// known. Everything comes from the view's snapshot and stats batch.
func (v *containersView) Detail() (string, []components.DetailSection, bool) {
	c, ok := v.selected()
	if !ok {
		return "", nil, false
	}
	secs := make([]components.DetailSection, 0, 5)
	secs = append(secs, components.DetailSection{Title: "Container", Fields: []components.DetailField{
		{Label: "STATE", Values: []components.DetailValue{toneValue(containerTone(c.State), displayStatus(c))}},
		field("IMAGE", displayImage(c.Image)),
		field("CREATED", humanAge(c.Created, v.now())),
		{Label: "PORTS", Values: portValues(c.Ports)},
	}})
	if sec, ok := composeSection(c); ok {
		secs = append(secs, sec)
	}
	secs = append(secs,
		components.DetailSection{Title: "Network", Fields: []components.DetailField{{Values: networkValues(c)}}},
		components.DetailSection{Title: "Mounts", Fields: []components.DetailField{{Values: mountValues(c.Mounts)}}},
	)
	if v.statsCols {
		secs = append(secs, v.usageSection(c))
	}
	return store.ContainerName(c), secs, true
}

// portValues returns one value per port mapping, as the PORTS column shows
// them (see FormatPorts); none for a container without ports.
func portValues(ports []container.PortSummary) []components.DetailValue {
	s := FormatPorts(ports)
	if s == "" {
		return nil
	}
	return plainValues(strings.Split(s, ", ")...)
}

// composeSection returns c's Compose project and service, or false when c
// has neither label.
func composeSection(c container.Summary) (components.DetailSection, bool) {
	project, service := c.Labels[store.ComposeProjectLabel], c.Labels[store.ComposeServiceLabel]
	if project == "" && service == "" {
		return components.DetailSection{}, false
	}
	return components.DetailSection{Title: "Compose", Fields: []components.DetailField{
		field("PROJECT", project),
		field("SERVICE", service),
	}}, true
}

// networkValues returns one value per network c is attached to, sorted by
// name: the name, then c's address on it when it has one (IPv4, or else
// IPv6), the addresses lined up.
func networkValues(c container.Summary) []components.DetailValue {
	if c.NetworkSettings == nil || len(c.NetworkSettings.Networks) == 0 {
		return nil
	}
	type endpoint struct{ name, addr string }
	eps := make([]endpoint, 0, len(c.NetworkSettings.Networks))
	for name, ep := range c.NetworkSettings.Networks {
		e := endpoint{name: detailText(name)}
		if ep != nil {
			switch {
			case ep.IPAddress.IsValid():
				e.addr = ep.IPAddress.String()
			case ep.GlobalIPv6Address.IsValid():
				e.addr = ep.GlobalIPv6Address.String()
			}
		}
		eps = append(eps, e)
	}
	slices.SortFunc(eps, func(a, b endpoint) int { return cmp.Or(cmp.Compare(a.name, b.name), cmp.Compare(a.addr, b.addr)) })
	names := make([]string, len(eps))
	for i, e := range eps {
		names[i] = e.name
	}
	col := pairColumn(names)
	vals := make([]components.DetailValue, len(eps))
	for i, e := range eps {
		// The address is the tail, so a name too wide for the pane is cut
		// rather than the address.
		vals[i] = components.PlainValueTail(pairTail(e.name, e.addr, col))
	}
	return vals
}

// mountValues returns one value per mount, sorted by destination: its
// source (the volume's name, shortened as an ID when it is longer, or the
// host path, its start cut beyond maxMountSource cells) → its destination,
// followed by "(ro)" when it is read-only, which stays in view when the
// line is cut.
func mountValues(mounts []container.MountPoint) []components.DetailValue {
	if len(mounts) == 0 {
		return nil
	}
	ms := slices.Clone(mounts)
	slices.SortStableFunc(ms, func(a, b container.MountPoint) int { return cmp.Compare(a.Destination, b.Destination) })
	vals := make([]components.DetailValue, len(ms))
	for i, m := range ms {
		var src string
		switch {
		case m.Type == mount.TypeVolume && isAnonymousName(m.Name):
			// An anonymous volume's name is a 64-digit ID: shortened as IDs
			// are, so the destination stays in view.
			src = store.ShortID(m.Name)
		case m.Type == mount.TypeVolume && m.Name != "":
			src = components.Truncate(detailText(m.Name), maxMountSource)
		case m.Source != "":
			src = shortPath(detailText(m.Source), maxMountSource)
		default:
			src = "-"
		}
		// The read-only marker is the tail, so it stays in view when the
		// destination is cut.
		var ro string
		if !m.RW {
			ro = " (ro)"
		}
		vals[i] = components.PlainValueTail(src+" → "+detailText(m.Destination), ro)
	}
	return vals
}

// usageSection returns c's CPU and MEM as its row shows them in the stats
// layout, in the same usage tones, and a memory meter under MEM when c's
// memory limit is known.
func (v *containersView) usageSection(c container.Summary) components.DetailSection {
	cpu, mem := v.statsCells(c)
	cpuTone, memTone, meter, hasMeter := statsLevels(shownStats(c, v.conn, v.stats))
	memVals := []components.DetailValue{components.TonedValue(mem, memTone)}
	if hasMeter {
		// The table draws its meter in the row's tone unless the usage has
		// its own, and so does the pane.
		barTone := memTone
		if barTone == components.ToneDefault {
			barTone = containerTone(c.State)
		}
		memVals = append(memVals, components.TonedValue(components.Bar(meter, detailMeterWidth), barTone))
	}
	return components.DetailSection{Title: "Usage", Fields: []components.DetailField{
		{Label: "CPU", Values: []components.DetailValue{components.TonedValue(cpu, cpuTone)}},
		{Label: "MEM", Values: memVals},
	}}
}

// isAnonymousName reports whether a volume name is the 64 lower-case hex
// digits the engine generates for an anonymous volume.
func isAnonymousName(name string) bool {
	return len(name) == 64 && strings.Trim(name, "0123456789abcdef") == ""
}
