package config

import (
	"fmt"
	"gopkg.in/yaml.v3"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Server  ServerConfig  `yaml:"server"`
	Storage StorageConfig `yaml:"storage"`
	BT      BTConfig      `yaml:"bt"`
	Stream  StreamConfig  `yaml:"stream"`
	Auth    AuthConfig    `yaml:"auth"`
	Log     LogConfig     `yaml:"log"`
}
type ServerConfig struct {
	Listen  string `yaml:"listen"`
	BaseURL string `yaml:"base_url"`
}
type StorageConfig struct {
	DataDir      string   `yaml:"data_dir"`
	DownloadDir  string   `yaml:"download_dir"`
	DBPath       string   `yaml:"db_path"`
	DiskQuotaGB  int64    `yaml:"disk_quota_gb"`
	LibraryGB    int64    `yaml:"library_gb"`
	MediaCacheMB int64    `yaml:"media_cache_mb"`
	HTTPHosts    []string `yaml:"http_hosts"`
}
type BTConfig struct {
	ListenPort               int           `yaml:"listen_port"`
	Seed                     bool          `yaml:"seed"`
	MaxActiveTasks           int           `yaml:"max_active_tasks"`
	MaxTasks                 int           `yaml:"max_tasks"`
	MaxConnectionsPerTorrent int           `yaml:"max_connections_per_torrent"`
	MetadataTimeout          time.Duration `yaml:"metadata_timeout"`
	PublicMetadataCache      bool          `yaml:"public_metadata_cache"`
	MetadataSources          []string      `yaml:"metadata_sources"`
	RefreshTrackers          bool          `yaml:"refresh_trackers"`
	ExtraTrackers            []string      `yaml:"extra_trackers"`
	UploadRateLimitKBPS      int           `yaml:"upload_rate_limit_kbps"`
	DownloadRateLimitKBPS    int           `yaml:"download_rate_limit_kbps"`
}
type StreamConfig struct {
	TorrServerPort  int           `yaml:"torrserver_port"`
	FallbackAfter   time.Duration `yaml:"fallback_after"`
	FallbackTimeout time.Duration `yaml:"fallback_timeout"`
	ReadaheadMB     int64         `yaml:"readahead_mb"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	AutoResume      bool          `yaml:"auto_resume"`
	MaxConnections  int           `yaml:"max_connections"`
}
type AuthConfig struct {
	Enabled           bool          `yaml:"enabled"`
	AdminUsername     string        `yaml:"admin_username"`
	AdminPasswordHash string        `yaml:"admin_password_hash"`
	SessionTTL        time.Duration `yaml:"session_ttl"`
	SecureCookie      bool          `yaml:"secure_cookie"`
}
type LogConfig struct {
	Level string `yaml:"level"`
}

// Default returns conservative, local-only defaults.
func Default() Config {
	return Config{
		Server:  ServerConfig{Listen: "127.0.0.1:7799"},
		Storage: StorageConfig{DataDir: "./data", DownloadDir: "./data/downloads", DBPath: "./data/app.db", DiskQuotaGB: 200, LibraryGB: 10, MediaCacheMB: 1024},
		BT: BTConfig{
			ListenPort: 42069, MaxActiveTasks: 3, MaxTasks: 100, MaxConnectionsPerTorrent: 80,
			MetadataTimeout: 30 * time.Minute,
		},
		Stream: StreamConfig{ReadaheadMB: 16, ReadTimeout: 60 * time.Second, AutoResume: true, MaxConnections: 3,
			FallbackAfter: 8 * time.Second, FallbackTimeout: 180 * time.Second},
		Auth: AuthConfig{Enabled: true, AdminUsername: "admin", SessionTTL: 7 * 24 * time.Hour}, Log: LogConfig{Level: "info"},
	}
}

// Load applies YAML then environment overrides; relative paths use the config directory.
func Load(path string) (Config, error) {
	c := Default()
	if path != "" {
		b, e := os.ReadFile(path)
		if e != nil {
			return c, e
		}
		if e = yaml.Unmarshal(b, &c); e != nil {
			return c, e
		}
	}
	if e := env(reflect.ValueOf(&c).Elem(), "MP"); e != nil {
		return c, e
	}
	if e := c.Validate(); e != nil {
		return c, e
	}
	base := "."
	if path != "" {
		base = filepath.Dir(path)
	}
	for _, p := range []*string{&c.Storage.DataDir, &c.Storage.DownloadDir, &c.Storage.DBPath} {
		if !filepath.IsAbs(*p) {
			*p = filepath.Join(base, *p)
		}
	}
	return c, nil
}

func env(v reflect.Value, prefix string) error {
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		key := prefix + "_" + strings.ToUpper(v.Type().Field(i).Tag.Get("yaml"))
		if f.Kind() == reflect.Struct {
			if e := env(f, key); e != nil {
				return e
			}
			continue
		}
		raw, ok := os.LookupEnv(key)
		if !ok {
			continue
		}
		if f.Type() == reflect.TypeFor[time.Duration]() {
			d, e := time.ParseDuration(raw)
			if e != nil {
				return fmt.Errorf("%s: %w", key, e)
			}
			f.SetInt(int64(d))
			continue
		}
		switch f.Kind() {
		case reflect.String:
			f.SetString(raw)
		case reflect.Bool:
			b, e := strconv.ParseBool(raw)
			if e != nil {
				return fmt.Errorf("%s: %w", key, e)
			}
			f.SetBool(b)
		case reflect.Int, reflect.Int64:
			n, e := strconv.ParseInt(raw, 10, 64)
			if e != nil {
				return fmt.Errorf("%s: %w", key, e)
			}
			f.SetInt(n)
		case reflect.Slice:
			var items []string
			if raw != "" {
				for _, x := range strings.Split(raw, ",") {
					items = append(items, strings.TrimSpace(x))
				}
			}
			f.Set(reflect.ValueOf(items))
		}
	}
	return nil
}

// Validate rejects unsafe or inconsistent settings before startup.
func (c Config) Validate() error {
	if c.Storage.LibraryGB < 1 || c.Storage.LibraryGB > 16384 || c.Storage.MediaCacheMB < 1 || c.Storage.MediaCacheMB > 1048576 {
		return fmt.Errorf("视频库容量或视频缓存上限无效")
	}
	if err := c.validateSources(); err != nil {
		return err
	}
	if c.Stream.TorrServerPort < 0 || c.Stream.TorrServerPort > 65535 || c.Stream.ReadaheadMB > 512 {
		return fmt.Errorf("备用引擎端口无效或预读超过 512 MiB")
	}
	if c.Stream.TorrServerPort != 0 && (c.Stream.FallbackAfter <= 0 || c.Stream.FallbackAfter >= c.Stream.ReadTimeout ||
		c.Stream.FallbackTimeout < c.Stream.ReadTimeout || c.Stream.FallbackTimeout > 10*time.Minute) {
		return fmt.Errorf("备用引擎启动延迟必须小于读取超时，总等待上限须在读取超时和 10 分钟之间")
	}
	if c.Auth.Enabled && (strings.TrimSpace(c.Auth.AdminUsername) == "" || len(c.Auth.AdminUsername) > 64) {
		return fmt.Errorf("管理员账号不能为空且不能超过 64 字节")
	}
	if c.Server.BaseURL != "" {
		return fmt.Errorf("server.base_url 暂不支持，请通过独立域名部署")
	}
	if c.BT.ListenPort < 0 || c.BT.ListenPort > 65535 || c.BT.MaxActiveTasks < 1 || c.BT.MaxTasks < 1 || c.BT.MaxConnectionsPerTorrent < 1 {
		return fmt.Errorf("BT 端口或任务限制无效")
	}
	if c.BT.MetadataTimeout <= 0 || c.Stream.ReadTimeout <= 0 || c.Auth.SessionTTL <= 0 || c.Stream.ReadaheadMB < 1 || c.Stream.MaxConnections < 1 {
		return fmt.Errorf("超时与播放限制必须为正数")
	}
	if c.Storage.DiskQuotaGB < 0 || c.Storage.DataDir == "" || c.Storage.DownloadDir == "" || c.Storage.DBPath == "" {
		return fmt.Errorf("存储配置无效")
	}
	if c.BT.UploadRateLimitKBPS < 0 || c.BT.DownloadRateLimitKBPS < 0 {
		return fmt.Errorf("限速不能为负数")
	}
	if !c.Auth.Enabled {
		host, _, e := net.SplitHostPort(c.Server.Listen)
		if e != nil || !(host == "localhost" || net.ParseIP(host).IsLoopback()) {
			return fmt.Errorf("关闭鉴权时只允许监听回环地址")
		}
	}
	return nil
}
