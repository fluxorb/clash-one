package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"time"
)

// SubscriptionInfo holds parsed subscription-userinfo header metrics.
type SubscriptionInfo struct {
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
	Total    int64 `json:"total"`
	Expire   int64 `json:"expire"`
}

type SourceUsage struct {
	Name string `json:"name"`
	SubscriptionInfo
}

// Built-in local template identifiers.
const (
	TemplateACL4SSR      = "acl4ssr"       // ACL4SSR 增强版（不按国家分组）
	TemplateRegionalAuto = "regional-auto" // 全球地区智能分流版（按国家/地区自动测速分组）
)

// Profile represents a remote subscription or local/pasted node profile.
type Profile struct {
	FileComments   map[string][3]string `json:"fileComments,omitempty"`
	FileOverrides  string               `json:"fileOverrides,omitempty"`
	PrependRules   []string             `json:"prependRules,omitempty"`
	AppendRules    []string             `json:"appendRules,omitempty"`
	ID             string               `json:"id"`
	Name           string               `json:"name"`
	Description    string               `json:"description,omitempty"`
	Type           string               `json:"type"`               // "remote" | "local"
	URL            string               `json:"url,omitempty"`      // editable subscription URLs and fixed node links
	UseTemplate    bool                 `json:"useTemplate"`        // whether to wrap nodes with built-in local template
	Template       string               `json:"template,omitempty"` // "acl4ssr" | "regional-auto"
	Prefix         string               `json:"prefix,omitempty"`
	UserAgent      string               `json:"userAgent,omitempty"`
	HTTPTimeout    int                  `json:"httpTimeout,omitempty"` // seconds, 0 = default (25s)
	UpdateInterval int                  `json:"updateInterval"`        // minutes, 0 = manual only
	UseSystemProxy bool                 `json:"useSystemProxy"`
	UseCoreProxy   bool                 `json:"useCoreProxy"`
	AllowInsecure  bool                 `json:"allowInsecure"`
	AutoUpdate     bool                 `json:"autoUpdate"`
	FixedOnly      bool                 `json:"fixedOnly,omitempty"`
	RawContent     string               `json:"rawContent,omitempty"`
	SourceFormat   string               `json:"sourceFormat,omitempty"` // "clash-yaml" | "uri-list" | "base64"
	NodeCount      int                  `json:"nodeCount"`
	UserInfo       *SubscriptionInfo    `json:"userInfo,omitempty"`
	SourceUsage    []SourceUsage        `json:"sourceUsage,omitempty"`
	LastUpdated    *time.Time           `json:"lastUpdated,omitempty"`
	LastStatus     string               `json:"lastStatus"` // "idle" | "success" | "error"
	LastError      string               `json:"lastError,omitempty"`
	LastDuration   int64                `json:"lastDurationMs,omitempty"`
	CreatedAt      time.Time            `json:"createdAt"`
}

// Settings holds global mihomo runtime settings controlled from the Web UI.
type Settings struct {
	ProxyUsers         []ProxyUser `json:"-"`
	ProxyRevision      int         `json:"proxyRevision,omitempty"`
	ProxyHostPort      int         `json:"proxyHostPort,omitempty"`
	ProxyHostConfirmed bool        `json:"proxyHostConfirmed,omitempty"`
	ProxyHostIP        string      `json:"proxyHostIP,omitempty"`
	ProxyAuthManaged   bool        `json:"proxyAuthManaged,omitempty"`
	ProxyAuthEnabled   bool        `json:"proxyAuthEnabled"`
	ProxyUsername      string      `json:"proxyUsername"`
	ProxyPasswordSet   bool        `json:"proxyPasswordSet"`
	ProxyPassword      string      `json:"-"`
	DirectUpdates      bool        `json:"directUpdates"`
	GeoDays            int         `json:"geoDays"`
	GeoTime            string      `json:"geoTime"`
	AutoGeo            bool        `json:"autoGeo"`
	MixedPort          int         `json:"mixedPort"`
	AllowLan           bool        `json:"allowLan"`
	IPv6               bool        `json:"ipv6"`
	Mode               string      `json:"mode"` // "rule" | "global" | "direct"
	LogLevel           string      `json:"logLevel"`
	TunEnable          bool        `json:"tunEnable"`
	TunStack           string      `json:"tunStack"` // "system" | "gvisor" | "mixed"
	UnifiedDelay       bool        `json:"unifiedDelay"`
	TCPConcurrent      bool        `json:"tcpConcurrent"`
	FakeIP             bool        `json:"fakeIp"`
	ControllerSecret   string      `json:"controllerSecret"`
}

// AppState is the persisted root state stored in state.json.
type AppState struct {
	ProxyFile       string    `json:"proxyFile,omitempty"`
	ProxyDigest     string    `json:"proxyDigest,omitempty"`
	ActiveProfileID string    `json:"activeProfileId"`
	Profiles        []Profile `json:"profiles"`
	Settings        Settings  `json:"settings"`
}

// Store manages thread-safe persistence of AppState.
type Store struct {
	mu    sync.RWMutex
	path  string
	state AppState
}

func DefaultSettings() Settings {
	return Settings{
		GeoDays: 7, GeoTime: "04:00", MixedPort: 7890,
		AllowLan:      true,
		IPv6:          false,
		Mode:          "rule",
		LogLevel:      "info",
		TunEnable:     false,
		TunStack:      "mixed",
		UnifiedDelay:  true,
		TCPConcurrent: true,
		FakeIP:        true,
	}
}

func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		path: filepath.Join(dataDir, "state.json"),
		state: AppState{
			Profiles: []Profile{},
			Settings: DefaultSettings(),
		},
	}
	if err := s.load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var st AppState
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	if st.Settings.GeoDays == 0 {
		st.Settings.GeoDays = 7
		st.Settings.GeoTime = "04:00"
	}
	if st.Settings.MixedPort == 0 {
		if st.Settings.ProxyAuthEnabled {
			st.Settings.MixedPort = 7890
		} else {
			st.Settings = DefaultSettings()
		}
	}
	if st.Profiles == nil {
		st.Profiles = []Profile{}
	}
	for i := range st.Profiles {
		if st.Profiles[i].Template == "" {
			st.Profiles[i].Template = TemplateACL4SSR
		}
	}
	s.readProxySecret(&st)
	s.state = st
	return nil
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) Snapshot() AppState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.state
	cp.Settings.ProxyUsers = slices.Clone(cp.Settings.ProxyUsers)
	cp.Profiles = make([]Profile, len(s.state.Profiles))
	copy(cp.Profiles, s.state.Profiles)
	return cp
}

// Commit publishes a private snapshot only after the atomic state write succeeds.
func (s *Store) Commit(next AppState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.state
	staged, err := s.stageProxySecret(&next)
	if err != nil {
		return err
	}
	s.state = next
	if err := s.saveLocked(); err != nil {
		s.state = old
		if staged != "" {
			os.Remove(staged)
		}
		return err
	}
	if old.ProxyFile != next.ProxyFile && secretName.MatchString(old.ProxyFile) {
		os.Remove(filepath.Join(filepath.Dir(s.path), old.ProxyFile))
	}
	return nil
}

func (s *Store) GetSettings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg := s.state.Settings
	cfg.ProxyUsers = slices.Clone(cfg.ProxyUsers)
	return cfg
}

func (s *Store) UpdateSettings(fn func(*Settings)) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.state.Settings)
	if err := s.saveLocked(); err != nil {
		return s.state.Settings, err
	}
	return s.state.Settings, nil
}

func (s *Store) ListProfiles() ([]Profile, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Profile, len(s.state.Profiles))
	copy(out, s.state.Profiles)
	return out, s.state.ActiveProfileID
}

func (s *Store) GetProfile(id string) (Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.state.Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

func (p Profile) Equal(other Profile) bool {
	return reflect.DeepEqual(p, other)
}

// A slow refresh must not undo a concurrent edit to the source list or
// recreate a deleted profile. Both snapshots originate in this store.
func (s *Store) SaveRefresh(before, after Profile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, current := range s.state.Profiles {
		if current.ID == after.ID && current.Equal(before) {
			s.state.Profiles[i] = after
			if err := s.saveLocked(); err != nil {
				s.state.Profiles[i] = current
				return err
			}
			return nil
		}
	}
	return errors.New("更新期间配置已变更，请重新加载后再试")
}
