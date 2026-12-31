package media

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"github.com/SaiArnav/ZetaChat/internal/quiet"
)

// VideoThumb grabs a small JPEG from a video with ffmpeg. Without ffmpeg it
// returns nil: the video still arrives as a video, just without a preview
// until the phone has downloaded it.
func VideoThumb(path string) []byte { return VideoPoster(path, 100) }

// VideoPoster is the first picture of a video, at most width wide.
func VideoPoster(path string, width int) []byte {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil
	}
	in, err := Inspect(path)
	if err != nil {
		return nil
	}
	// The format is fixed and only files are read: a received "video" could
	// be a playlist that points elsewhere.
	format := "mov"
	switch in.Mime {
	case "video/mp4", "video/quicktime", "video/3gpp":
	case "video/webm", "video/x-matroska":
		format = "matroska"
	case "video/avi":
		format = "avi"
	default:
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := quiet.CommandContext(ctx, bin, "-v", "error", "-protocol_whitelist", "file", "-f", format, "-i", "file:"+path,
		"-frames:v", "1", "-vf", fmt.Sprintf("scale='min(%d,iw)':-2", width), "-f", "mjpeg", "-").Output()
	if err != nil {
		return nil
	}
	return out
}
