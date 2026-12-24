package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	pollInterval   = 15 * time.Second
	createTimeout  = 20 * time.Minute
	idleWarnBefore = 5 * time.Minute
)

type ViewState struct {
	Status      string
	IP          string
	HTTPSReady  bool
	Hourly      float64
	SessionCost float64
	Busy        bool
	HasDroplet  bool
	LogLine     string
}

type Callbacks struct {
	OnState    func(ViewState)
	OnLog      func(string)
	OnNotify   func(title, body string)
	OnIdleWarn func(remaining time.Duration, keep func(), destroyNow func())
}

type Manager struct {
	mu       sync.Mutex
	cfg      Config
	client   *Client
	cb       Callbacks
	droplet  Droplet
	hourly   float64
	httpsOK  bool
	busy     bool
	status   string
	lastAct  time.Time
	keptAt   time.Time
	warnOpen bool
	stopPoll chan struct{}
}

func NewManager(cfg Config, cb Callbacks) *Manager {
	m := &Manager{
		cfg:    cfg,
		cb:     cb,
		status: "No Droplet",
	}
	if strings.TrimSpace(cfg.APIToken) != "" {
		m.client = NewClient(cfg.APIToken)
	}
	return m
}

func (m *Manager) SetConfig(cfg Config) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = cfg
	if strings.TrimSpace(cfg.APIToken) != "" {
		m.client = NewClient(cfg.APIToken)
	} else {
		m.client = nil
	}
}

func (m *Manager) Snapshot() ViewState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.viewLocked()
}

func (m *Manager) viewLocked() ViewState {
	ip := m.droplet.PublicIPv4()
	cost := 0.0
	if m.hourly > 0 && !m.droplet.CreatedAt.IsZero() && m.droplet.ID != 0 {
		hours := time.Since(m.droplet.CreatedAt).Hours()
		if hours < 0 {
			hours = 0
		}
		cost = hours * m.hourly
	}
	return ViewState{
		Status:      m.status,
		IP:          ip,
		HTTPSReady:  m.httpsOK && ip != "",
		Hourly:      m.hourly,
		SessionCost: cost,
		Busy:        m.busy,
		HasDroplet:  m.droplet.ID != 0,
	}
}

func (m *Manager) emit() {
	st := m.Snapshot()
	if m.cb.OnState != nil {
		m.cb.OnState(st)
	}
}

func (m *Manager) logf(format string, args ...any) {
	if m.cb.OnLog != nil {
		m.cb.OnLog(fmt.Sprintf(format, args...))
	}
}

func (m *Manager) setStatus(status string) {
	m.mu.Lock()
	m.status = status
	m.mu.Unlock()
	m.emit()
}

func (m *Manager) Start(ctx context.Context) {
	m.Refresh(ctx)
	go m.loop(ctx)
}

func (m *Manager) loop(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.pollOnce(ctx)
		}
	}
}

func (m *Manager) Refresh(ctx context.Context) {
	m.mu.Lock()
	if m.busy {
		m.mu.Unlock()
		return
	}
	client := m.client
	cfg := m.cfg
	m.mu.Unlock()

	if client == nil {
		m.setStatus("Set API token in Settings")
		return
	}
	if err := cfg.ValidateForAPI(); err != nil {
		m.setStatus(err.Error())
		return
	}

	m.refreshPrice(ctx, client, cfg)
	d, err := m.lookupDroplet(ctx, client, cfg.DropletName)
	if err != nil {
		m.logf("status check failed: %v", err)
		m.setStatus(err.Error())
		return
	}
	m.mu.Lock()
	if d.ID == 0 {
		m.droplet = Droplet{}
		m.httpsOK = false
		m.status = "No Droplet"
		m.mu.Unlock()
		m.emit()
		return
	}
	m.droplet = d
	if d.Status == "active" && d.PublicIPv4() != "" {
		m.status = "Running"
	} else {
		m.status = d.Status
	}
	ip := d.PublicIPv4()
	needProbe := ip != ""
	m.mu.Unlock()
	if needProbe {
		m.probeHTTPS(ctx, ip)
	} else {
		m.mu.Lock()
		m.httpsOK = false
		m.mu.Unlock()
	}
	m.emit()
}

func (m *Manager) pollOnce(ctx context.Context) {
	m.mu.Lock()
	busy := m.busy
	has := m.droplet.ID != 0
	m.mu.Unlock()
	if busy || !has {
		return
	}
	m.Refresh(ctx)
	m.checkIdle(ctx)
}

func (m *Manager) refreshPrice(ctx context.Context, client *Client, cfg Config) {
	sizes, err := client.ListSizes(ctx)
	if err != nil {
		m.logf("size lookup failed: %v", err)
		return
	}
	if size, ok := FindSize(sizes, cfg.Size); ok {
		m.mu.Lock()
		m.hourly = size.PriceHourly
		m.mu.Unlock()
	}
}

func (m *Manager) lookupDroplet(ctx context.Context, client *Client, name string) (Droplet, error) {
	list, err := client.ListGPUDropletsByName(ctx, name)
	if err != nil {
		return Droplet{}, err
	}
	switch len(list) {
	case 0:
		return Droplet{}, nil
	case 1:
		return list[0], nil
	default:
		return Droplet{}, fmt.Errorf("found %d GPU droplets named %q; refuse to continue", len(list), name)
	}
}

func (m *Manager) probeHTTPS(ctx context.Context, ip string) {
	err := ProbeHTTPSReady(ctx, ip)
	m.mu.Lock()
	was := m.httpsOK
	m.httpsOK = err == nil
	readyNow := m.httpsOK && !was
	if m.httpsOK && m.lastAct.IsZero() {
		m.lastAct = time.Now()
	}
	cfg := m.cfg
	m.mu.Unlock()
	if readyNow {
		m.logf("Open WebUI is ready at https://%s/", ip)
		if m.cb.OnNotify != nil {
			m.cb.OnNotify("dropman", "Open WebUI is ready")
		}
	}
	if err == nil && cfg.AdminPassword != "" {
		if hb, hbErr := FetchHeartbeat(ctx, ip, cfg.AdminPassword); hbErr == nil && hb.LastActivity > 0 {
			act := time.Unix(int64(hb.LastActivity), 0)
			m.mu.Lock()
			if act.After(m.lastAct) {
				m.lastAct = act
			}
			m.mu.Unlock()
		}
	}
}

func (m *Manager) Create(ctx context.Context) {
	m.mu.Lock()
	if m.busy {
		m.mu.Unlock()
		return
	}
	m.busy = true
	m.status = "Creating…"
	cfg := m.cfg
	client := m.client
	m.mu.Unlock()
	m.emit()
	defer func() {
		m.mu.Lock()
		m.busy = false
		m.mu.Unlock()
		m.emit()
	}()

	if client == nil {
		m.fail("API token is required")
		return
	}
	if err := cfg.ValidateForCreate(); err != nil {
		m.fail(err.Error())
		return
	}

	existing, err := m.lookupDroplet(ctx, client, cfg.DropletName)
	if err != nil {
		m.fail(err.Error())
		return
	}
	if existing.ID != 0 {
		m.mu.Lock()
		m.droplet = existing
		m.status = "Running"
		m.mu.Unlock()
		m.fail(fmt.Sprintf("droplet named %q already exists", cfg.DropletName))
		return
	}

	vol, err := m.ensureVolume(ctx, client, cfg)
	if err != nil {
		m.fail(err.Error())
		return
	}
	m.logf("using volume %s (%s)", vol.Name, vol.ID)

	userData, err := RenderUserData(cfg.UserDataTemplate, cfg, vol.Name)
	if err != nil {
		m.fail(err.Error())
		return
	}

	req := CreateDropletRequest{
		Name:       cfg.DropletName,
		Region:     cfg.Region,
		Size:       cfg.Size,
		Image:      ParseImage(cfg.Image),
		Volumes:    []string{vol.ID},
		UserData:   userData,
		Backups:    false,
		Monitoring: true,
	}
	if fp := strings.TrimSpace(cfg.SSHFingerprint); fp != "" {
		req.SSHKeys = []string{fp}
	}

	m.logf("creating droplet %s in %s", cfg.DropletName, cfg.Region)
	created, err := client.CreateDroplet(ctx, req)
	if err != nil {
		m.fail(err.Error())
		return
	}
	m.mu.Lock()
	m.droplet = created
	m.httpsOK = false
	m.lastAct = time.Time{}
	m.keptAt = time.Time{}
	m.mu.Unlock()

	deadline := time.Now().Add(createTimeout)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return
		}
		d, err := client.GetDroplet(ctx, created.ID)
		if err != nil {
			m.logf("waiting for droplet: %v", err)
		} else {
			m.mu.Lock()
			m.droplet = d
			if d.Status == "active" && d.PublicIPv4() != "" {
				m.status = "Running"
			}
			m.mu.Unlock()
			m.emit()
			if d.Status == "active" && d.PublicIPv4() != "" {
				m.logf("droplet active at %s", d.PublicIPv4())
				break
			}
		}
		time.Sleep(5 * time.Second)
	}

	m.mu.Lock()
	ip := m.droplet.PublicIPv4()
	active := m.droplet.Status == "active" && ip != ""
	m.mu.Unlock()
	if !active {
		m.fail("timed out waiting for droplet to become active")
		return
	}

	m.logf("waiting for https://%s/", ip)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return
		}
		m.probeHTTPS(ctx, ip)
		m.mu.Lock()
		ok := m.httpsOK
		m.mu.Unlock()
		if ok {
			m.setStatus("Running")
			return
		}
		time.Sleep(5 * time.Second)
	}
	m.logf("HTTPS not ready within 20 minutes; droplet stays running")
	m.setStatus("Running")
}

func (m *Manager) Destroy(ctx context.Context) {
	m.mu.Lock()
	if m.busy {
		m.mu.Unlock()
		return
	}
	m.busy = true
	m.status = "Destroying…"
	cfg := m.cfg
	client := m.client
	m.mu.Unlock()
	m.emit()
	defer func() {
		m.mu.Lock()
		m.busy = false
		m.mu.Unlock()
		m.emit()
	}()

	if client == nil {
		m.fail("API token is required")
		return
	}
	d, err := m.lookupDroplet(ctx, client, cfg.DropletName)
	if err != nil {
		m.fail(err.Error())
		return
	}
	if d.ID == 0 {
		m.mu.Lock()
		m.droplet = Droplet{}
		m.httpsOK = false
		m.status = "No Droplet"
		m.mu.Unlock()
		m.fail(fmt.Sprintf("no GPU droplet named %q", cfg.DropletName))
		return
	}
	m.logf("destroying droplet %d", d.ID)
	if err := client.DeleteDroplet(ctx, d.ID); err != nil {
		m.fail(err.Error())
		return
	}
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		_, err := client.GetDroplet(ctx, d.ID)
		if IsNotFound(err) {
			m.mu.Lock()
			m.droplet = Droplet{}
			m.httpsOK = false
			m.status = "No Droplet"
			m.lastAct = time.Time{}
			m.mu.Unlock()
			m.logf("droplet destroyed; volume kept")
			return
		}
		time.Sleep(3 * time.Second)
	}
	m.fail("timed out waiting for droplet destroy")
}

func (m *Manager) ensureVolume(ctx context.Context, client *Client, cfg Config) (Volume, error) {
	if id := strings.TrimSpace(cfg.VolumeID); id != "" {
		vol, err := client.GetVolume(ctx, id)
		if err != nil {
			return Volume{}, err
		}
		if vol.Region.Slug != "" && vol.Region.Slug != cfg.Region {
			return Volume{}, fmt.Errorf("volume %s is in %s, droplet region is %s", vol.ID, vol.Region.Slug, cfg.Region)
		}
		if len(vol.DropletIDs) > 0 {
			return Volume{}, fmt.Errorf("volume %s is already attached to a droplet", vol.ID)
		}
		return vol, nil
	}
	name, err := VolumeNameFromDroplet(cfg.DropletName)
	if err != nil {
		return Volume{}, err
	}
	found, err := client.ListVolumesByName(ctx, name, cfg.Region)
	if err != nil {
		return Volume{}, err
	}
	if len(found) > 1 {
		return Volume{}, fmt.Errorf("found %d volumes named %q in %s", len(found), name, cfg.Region)
	}
	if len(found) == 1 {
		vol := found[0]
		if len(vol.DropletIDs) > 0 {
			return Volume{}, fmt.Errorf("volume %s is already attached to a droplet", vol.ID)
		}
		return vol, nil
	}
	m.logf("creating volume %s (%d GB) in %s", name, cfg.VolumeSizeGB, cfg.Region)
	return client.CreateVolume(ctx, CreateVolumeRequest{
		Name:           name,
		Region:         cfg.Region,
		SizeGigabytes:  cfg.VolumeSizeGB,
		FilesystemType: "ext4",
		Description:    "dropman models and Open WebUI data",
	})
}

func (m *Manager) checkIdle(ctx context.Context) {
	m.mu.Lock()
	cfg := m.cfg
	if m.busy || m.droplet.ID == 0 || !m.httpsOK || cfg.IdleMinutes <= 0 {
		m.mu.Unlock()
		return
	}
	last := m.lastAct
	if m.keptAt.After(last) {
		last = m.keptAt
	}
	if last.IsZero() {
		last = time.Now()
		m.lastAct = last
	}
	timeout := time.Duration(cfg.IdleMinutes) * time.Minute
	idleFor := time.Since(last)
	remaining := timeout - idleFor
	warn := remaining <= idleWarnBefore
	already := m.warnOpen
	m.mu.Unlock()

	if idleFor >= timeout {
		m.logf("idle timeout reached; destroying droplet")
		m.Destroy(ctx)
		return
	}
	if warn && !already && m.cb.OnIdleWarn != nil {
		m.mu.Lock()
		m.warnOpen = true
		m.mu.Unlock()
		m.cb.OnIdleWarn(remaining, func() {
			m.mu.Lock()
			m.keptAt = time.Now()
			m.warnOpen = false
			m.mu.Unlock()
			m.logf("idle destroy cancelled")
		}, func() {
			m.mu.Lock()
			m.warnOpen = false
			m.mu.Unlock()
			go m.Destroy(context.Background())
		})
	}
}

func (m *Manager) fail(msg string) {
	m.logf("%s", msg)
	m.setStatus(msg)
}

func RegionsForSize(sizes []Size, slug string) ([]string, Size, error) {
	size, ok := FindSize(sizes, slug)
	if !ok {
		return nil, Size{}, fmt.Errorf("size %q not found", slug)
	}
	if len(size.Regions) == 0 {
		return nil, size, errors.New("size has no available regions")
	}
	return size.Regions, size, nil
}

func PreferRegion(regions []string, current string) string {
	if current != "" {
		for _, r := range regions {
			if r == current {
				return current
			}
		}
	}
	for _, r := range regions {
		if r == "tor1" {
			return "tor1"
		}
	}
	if len(regions) > 0 {
		return regions[0]
	}
	return current
}
