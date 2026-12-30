package task

import (
	"errors"
	"path"
	"strings"
	"time"
)

type Status string
type Mode string

const (
	DownloadMode Mode = "download"
	PlayOnlyMode Mode = "play_only"
)

const (
	Metadata    Status = "metadata"
	Waiting     Status = "waiting"
	Queued      Status = "queued"
	Downloading Status = "downloading"
	Streaming   Status = "streaming"
	Paused      Status = "paused"
	Completed   Status = "completed"
	Failed      Status = "failed"
)

var (
	errUnsafeMetadata    = errors.New("种子包含不安全路径")
	ErrNotFound          = errors.New("任务不存在")
	ErrFileNotFound      = errors.New("文件不存在")
	ErrInvalidTransition = errors.New("当前状态不允许此操作")
	ErrMetadataNotReady  = errors.New("还在获取资源信息")
	ErrQuota             = errors.New("磁盘空间不足或超出配额")
	ErrTooMany           = errors.New("任务数量已达上限")
	ErrInvalidSelection  = errors.New("文件索引无效")
	ErrInvalidMode       = errors.New("播放模式无效")
)

type File struct {
	Index     int    `json:"index"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Completed int64  `json:"completed"`
	Selected  bool   `json:"selected"`
	MediaType string `json:"mediaType"`
	Playable  string `json:"playable"`
}
type Task struct {
	ID                string     `json:"id"`
	Magnet            string     `json:"magnet"`
	Name              string     `json:"name"`
	Status            Status     `json:"status"`
	Mode              Mode       `json:"mode"`
	Error             string     `json:"error,omitempty"`
	TotalSize         int64      `json:"totalSize"`
	Completed         int64      `json:"completed"`
	Progress          float64    `json:"progress"`
	DownSpeed         int64      `json:"downSpeed"`
	UpSpeed           int64      `json:"upSpeed"`
	Peers             int        `json:"peers"`
	Seeders           int        `json:"seeders"`
	ETA               *int64     `json:"eta,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	CompletedAt       *time.Time `json:"completedAt,omitempty"`
	MetadataStartedAt *time.Time `json:"metadataStartedAt,omitempty"`
	Files             []File     `json:"files"`
}

// Classify reports advisory browser support based on extension, not codec.
func Classify(name string) (string, string) {
	switch strings.ToLower(path.Ext(name)) {
	case ".mp4", ".m4v", ".webm":
		return "video", "native"
	case ".mkv", ".mov":
		return "video", "maybe"
	case ".avi", ".wmv", ".flv", ".ts", ".rm", ".rmvb":
		return "video", "no"
	case ".mp3", ".m4a", ".wav", ".ogg":
		return "audio", "native"
	case ".flac":
		return "audio", "maybe"
	case ".srt", ".vtt", ".ass":
		return "subtitle", "no"
	default:
		return "other", "no"
	}
}

func clone(t *Task) *Task { copy := *t; copy.Files = append([]File{}, t.Files...); return &copy }
