package config

import (
	"fmt"
	"net/url"
	"strings"

	"magnet-player/server/internal/magnet"
)

func (c Config) validateSources() error {
	if len(c.BT.MetadataSources) > 4 {
		return fmt.Errorf("最多允许 4 个 HTTPS 元数据源")
	}
	for _, raw := range c.BT.MetadataSources {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Fragment != "" || magnet.ValidateTracker(raw) != nil ||
			strings.Count(raw, "{hash}")+strings.Count(raw, "{HASH}") != 1 {
			return fmt.Errorf("元数据源必须为带 {hash} 或 {HASH} 的公网 HTTPS 地址")
		}
	}
	return nil
}
