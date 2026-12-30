// Package torrentfile validates uploaded v1 metainfo without trusting external URLs or paths.
package torrentfile

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"magnet-player/server/internal/magnet"
	"math"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	MaxSizeMiB = 32
	MaxSize    = MaxSizeMiB << 20
	MaxFiles   = 20_000
)

var ErrInvalid = errors.New("种子文件无效")

type File struct {
	Meta   metainfo.MetaInfo
	Info   metainfo.Info
	Magnet *magnet.Magnet
}

// Parse bounds decoding, validates v1 pieces and paths, and strips untrusted metadata URLs.
func Parse(data []byte) (*File, error) {
	if len(data) == 0 || len(data) > MaxSize {
		return nil, fmt.Errorf("%w：文件为空或超过 %d MiB", ErrInvalid, MaxSizeMiB)
	}
	var mi metainfo.MetaInfo
	if err := decode(data, &mi); err != nil {
		return nil, fmt.Errorf("%w：无法读取 Bencode 格式", ErrInvalid)
	}
	var info metainfo.Info
	if err := decode(mi.InfoBytes, &info); err != nil {
		return nil, fmt.Errorf("%w：缺少有效的 info 字典", ErrInvalid)
	}
	if err := validateInfo(&info); err != nil {
		return nil, fmt.Errorf("%w：%s", ErrInvalid, err)
	}
	q := url.Values{"xt": {"urn:btih:" + mi.HashInfoBytes().HexString()}, "dn": {info.BestName()}}
	for _, tier := range mi.UpvertedAnnounceList() {
		for _, tr := range tier {
			if magnet.ValidateTracker(tr) == nil {
				q.Add("tr", tr)
			}
		}
	}
	m, err := magnet.Parse("magnet:?" + q.Encode())
	if err != nil {
		return nil, fmt.Errorf("%w：Tracker 信息过长", ErrInvalid)
	}
	clean := metainfo.MetaInfo{InfoBytes: mi.InfoBytes}
	for _, tr := range m.Trackers {
		clean.AnnounceList = append(clean.AnnounceList, []string{tr})
	}
	return &File{Meta: clean, Info: info, Magnet: m}, nil
}

func decode(data []byte, out any) error {
	d := bencode.NewDecoder(bytes.NewReader(data))
	d.MaxStrLen, d.MaxDepth = MaxSize, 32
	if err := d.Decode(out); err != nil {
		return err
	}
	return d.ReadEOF()
}

func validateInfo(info *metainfo.Info) error {
	if info.MetaVersion != 0 {
		return errors.New("当前仅支持 BitTorrent v1 种子")
	}
	if strings.Contains(info.Attr, "l") || len(info.SymlinkPath) > 0 {
		return errors.New("不支持符号链接文件")
	}
	if info.PieceLength <= 0 || info.PieceLength > 64<<20 || !safeSegment(info.BestName()) {
		return errors.New("分片大小或资源名称无效")
	}
	if len(info.Files) > MaxFiles {
		return fmt.Errorf("文件数量不能超过 %d", MaxFiles)
	}
	if len(info.Files) > 0 && info.Length != 0 {
		return errors.New("文件布局无效")
	}
	total := info.Length
	paths := map[string]bool{}
	for _, f := range info.Files {
		if f.Length < 0 || total > math.MaxInt64-f.Length || len(f.BestPath()) == 0 {
			return errors.New("文件大小或路径无效")
		}
		total += f.Length
		for _, part := range f.BestPath() {
			if !safeSegment(part) {
				return errors.New("文件路径包含不安全字符")
			}
		}
		key := strings.ToLower(strings.Join(f.BestPath(), "/"))
		if strings.Contains(f.Attr, "l") || len(f.SymlinkPath) > 0 {
			return errors.New("不支持符号链接文件")
		}
		if paths[key] {
			return errors.New("文件路径重复")
		}
		paths[key] = true
	}
	if err := validatePathConflicts(paths); err != nil {
		return err
	}
	count := total / info.PieceLength
	if total%info.PieceLength != 0 {
		count++
	}
	if total < 0 || len(info.Pieces)%20 != 0 || int64(len(info.Pieces)/20) != count {
		return errors.New("分片校验值与文件大小不匹配")
	}
	return nil
}

func validatePathConflicts(paths map[string]bool) error {
	for key := range paths {
		for i := strings.LastIndex(key, "/"); i >= 0; i = strings.LastIndex(key, "/") {
			key = key[:i]
			if paths[key] {
				return errors.New("文件与目录路径冲突")
			}
		}
	}
	return nil
}

func safeSegment(part string) bool {
	if !utf8.ValidString(part) || part == "" || part == "." || part == ".." || strings.TrimRight(part, " .") != part || len(part) > 255 {
		return false
	}
	for _, r := range part {
		if r < 32 || strings.ContainsRune("/\\:<>\"|?*", r) {
			return false
		}
	}
	stem := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
	return stem != "CON" && stem != "PRN" && stem != "AUX" && stem != "NUL" &&
		!(len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '1' && stem[3] <= '9')
}
